package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const installerUninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\app.one2shell.desktop`

func findMakensis() string {
	if p, err := exec.LookPath("makensis"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			p := filepath.Join(os.Getenv(env), "NSIS", "makensis.exe")
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		if cache, err := os.UserCacheDir(); err == nil {
			for _, rel := range []string{filepath.Join("mygo", "nsis-3.13", "Bin", "makensis.exe"), filepath.Join("mygo", "nsis-3.13", "makensis.exe")} {
				p := filepath.Join(cache, rel)
				if _, err := os.Stat(p); err == nil {
					return p
				}
			}
		}
	}
	return ""
}

func nsisPath(path string) string {
	path = strings.ReplaceAll(path, `$`, `$$`)
	return strings.ReplaceAll(path, `"`, `$\"`)
}

func nsisText(text string) string {
	return strings.NewReplacer(`$`, `$$`, `"`, `$\"`, "\n", `$\n`, "\r", `$\r`, "\t", `$\t`).Replace(text)
}

func fillRect(img *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

func drawCenteredText(img *image.NRGBA, f *opentype.Font, text string, size float64, c color.NRGBA, baseline int) error {
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return err
	}
	defer face.Close()
	width := font.MeasureString(face, text).Ceil()
	x := (img.Bounds().Dx() - width) / 2
	d := &font.Drawer{Dst: img, Src: image.NewUniform(c), Face: face, Dot: fixed.P(x, baseline)}
	d.DrawString(text)
	return nil
}

func drawText(img *image.NRGBA, f *opentype.Font, text string, size float64, c color.NRGBA, x, baseline int) error {
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return err
	}
	defer face.Close()
	d := &font.Drawer{Dst: img, Src: image.NewUniform(c), Face: face, Dot: fixed.P(x, baseline)}
	d.DrawString(text)
	return nil
}

func scaleLogo(src image.Image, size int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)
	return dst
}

func pasteLogo(dst *image.NRGBA, logo *image.NRGBA, x, y int) {
	r := image.Rect(x, y, x+logo.Bounds().Dx(), y+logo.Bounds().Dy())
	xdraw.Over.Draw(dst, r, logo, logo.Bounds().Min)
}

func icoFromPNG(data []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	var images [][]byte
	for _, size := range sizes {
		scaled := scaleLogo(src, size)
		var buf bytes.Buffer
		if err := png.Encode(&buf, scaled); err != nil {
			return nil, err
		}
		images = append(images, buf.Bytes())
	}
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for i, size := range sizes {
		dim := byte(size)
		if size >= 256 {
			dim = 0
		}
		out.Write([]byte{dim, dim, 0, 0})
		_ = binary.Write(&out, binary.LittleEndian, [2]uint16{1, 32})
		_ = binary.Write(&out, binary.LittleEndian, [2]uint32{uint32(len(images[i])), uint32(offset)})
		offset += len(images[i])
	}
	for _, img := range images {
		out.Write(img)
	}
	return out.Bytes(), nil
}

func renderInstallerAssets(p paths, version, work string) (iconPath, headerPath, welcomePath string, err error) {
	iconData, err := os.ReadFile(filepath.Join(p.app, "resources", "icon.png"))
	if err != nil {
		return "", "", "", err
	}
	ico, err := icoFromPNG(iconData)
	if err != nil {
		return "", "", "", err
	}
	iconPath = filepath.Join(work, "installer.ico")
	if err := os.WriteFile(iconPath, ico, 0o644); err != nil {
		return "", "", "", err
	}
	fontData, err := os.ReadFile(filepath.Join(p.app, "brand", "JetBrainsMono-Regular.ttf"))
	if err != nil {
		return "", "", "", err
	}
	typeface, err := opentype.Parse(fontData)
	if err != nil {
		return "", "", "", err
	}
	logo, err := png.Decode(bytes.NewReader(iconData))
	if err != nil {
		return "", "", "", err
	}
	bg := color.NRGBA{R: 0x13, G: 0x15, B: 0x22, A: 0xFF}
	text := color.NRGBA{R: 0xF2, G: 0xF3, B: 0xF7, A: 0xFF}
	muted := color.NRGBA{R: 0x8E, G: 0x93, B: 0xA8, A: 0xFF}
	accent := color.NRGBA{R: 0xFF, G: 0x9D, B: 0x79, A: 0xFF}

	// Header bitmap: 150x57, dark background, logo and wordmark.
	header := image.NewNRGBA(image.Rect(0, 0, 150, 57))
	fillRect(header, header.Bounds(), bg)
	pasteLogo(header, scaleLogo(logo, 30), 10, 13)
	if err := drawText(header, typeface, "one2shell", 14, text, 46, 34); err != nil {
		return "", "", "", err
	}
	fillRect(header, image.Rect(10, 49, 46, 51), accent)
	var hb bytes.Buffer
	if err := bmp.Encode(&hb, header); err != nil {
		return "", "", "", err
	}
	headerPath = filepath.Join(work, "header.bmp")
	if err := os.WriteFile(headerPath, hb.Bytes(), 0o644); err != nil {
		return "", "", "", err
	}

	// Welcome/finish bitmap: 164x314, dark panel with logo, wordmark and accent.
	welcome := image.NewNRGBA(image.Rect(0, 0, 164, 314))
	fillRect(welcome, welcome.Bounds(), bg)
	pasteLogo(welcome, scaleLogo(logo, 88), 38, 56)
	if err := drawCenteredText(welcome, typeface, "one2shell", 21, text, 184); err != nil {
		return "", "", "", err
	}
	if err := drawCenteredText(welcome, typeface, "native terminal", 9, muted, 207); err != nil {
		return "", "", "", err
	}
	fillRect(welcome, image.Rect(62, 224, 102, 227), accent)
	if err := drawCenteredText(welcome, typeface, "v"+version, 9, muted, 286); err != nil {
		return "", "", "", err
	}
	var wb bytes.Buffer
	if err := bmp.Encode(&wb, welcome); err != nil {
		return "", "", "", err
	}
	welcomePath = filepath.Join(work, "welcome.bmp")
	if err := os.WriteFile(welcomePath, wb.Bytes(), 0o644); err != nil {
		return "", "", "", err
	}
	return iconPath, headerPath, welcomePath, nil
}

// closeAppPS1 quits one2shell processes running from the folder in
// MYGO_APP_DIR, asking windows to close and force-stopping after 10 s.
const closeAppPS1 = `$ErrorActionPreference = 'SilentlyContinue'
$appDir = [string]$env:MYGO_APP_DIR
if ([string]::IsNullOrWhiteSpace($appDir)) { exit 0 }
$appDir = $appDir.Trim()
if (-not [IO.Path]::IsPathRooted($appDir)) { exit 0 }
$trimmed = $appDir.TrimEnd('\')
if ($trimmed.Length -lt 3 -or $trimmed -match '^[A-Za-z]:$') { exit 0 }
$dir = $trimmed + '\'
$installer = (Get-CimInstance Win32_Process -Filter "ProcessId=$PID").ParentProcessId
function Get-AppProcess {
	@(Get-CimInstance Win32_Process | Where-Object {
		$_.ExecutablePath -and $_.ProcessId -ne $PID -and $_.ProcessId -ne $installer -and $_.ExecutablePath.StartsWith($dir, [StringComparison]::OrdinalIgnoreCase)
	} | ForEach-Object { Get-Process -Id $_.ProcessId })
}
$running = Get-AppProcess
if ($running.Count -eq 0) { exit 0 }
if ($env:MYGO_APP_CHECK -eq '1') { exit 2 }
foreach ($p in $running) { [void]$p.CloseMainWindow() }
$deadline = (Get-Date).AddSeconds(10)
foreach ($p in $running) {
	$left = [int]($deadline - (Get-Date)).TotalMilliseconds
	if ($left -lt 0) { $left = 0 }
	[void]$p.WaitForExit($left)
}
$running = @(Get-AppProcess)
if ($running.Count -eq 0) { exit 0 }
$running | Stop-Process -Force
$deadline = (Get-Date).AddSeconds(10)
foreach ($p in $running) {
	$left = [int]($deadline - (Get-Date)).TotalMilliseconds
	if ($left -lt 0) { $left = 0 }
	[void]$p.WaitForExit($left)
}
if (@(Get-AppProcess).Count -gt 0) { exit 1 }
exit 0
`

func nsisCloseApp() string {
	var write strings.Builder
	for _, line := range strings.SplitAfter(closeAppPS1, "\n") {
		if line != "" {
			write.WriteString("  FileWrite $2 \"" + nsisText(strings.TrimSuffix(line, "\n")+"\r\n") + "\"\n")
		}
	}
	command := `'"$1" -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "& ([scriptblock]::Create([IO.File]::ReadAllText($$env:MYGO_APP_SCRIPT)))"'`
	running := nsisText("one2shell 正在运行。关闭它以继续？")
	stuck := nsisText("one2shell 仍在运行。请先退出它，然后再试一次。")
	var out strings.Builder
	for _, prefix := range []string{"", "un."} {
		out.WriteString(`; Quits one2shell processes running from the folder on the stack.
Function ` + prefix + `CloseApp
  Exch $0
  Push $1
  Push $2
  StrCmp $0 "" done
  StrCpy $1 "$WINDIR\Sysnative\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists $1 +2
  StrCpy $1 "$SYSDIR\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists $1 0 done
  InitPluginsDir
  FileOpen $2 "$PLUGINSDIR\close-app.ps1" w
` + write.String() + `  FileClose $2
  System::Call 'Kernel32::SetEnvironmentVariable(t "MYGO_APP_SCRIPT", t "$PLUGINSDIR\close-app.ps1")'
  System::Call 'Kernel32::SetEnvironmentVariable(t "MYGO_APP_DIR", t r0)'
  IfSilent close
  System::Call 'Kernel32::SetEnvironmentVariable(t "MYGO_APP_CHECK", t "1")'
  nsExec::Exec ` + command + `
  Pop $2
  System::Call 'Kernel32::SetEnvironmentVariable(t "MYGO_APP_CHECK", t "")'
  StrCmp $2 "2" 0 done
  MessageBox MB_OKCANCEL|MB_ICONEXCLAMATION "` + running + `" IDOK close
  Abort
  close:
  nsExec::Exec ` + command + `
  Pop $2
  StrCmp $2 "1" 0 done
  MessageBox MB_OK|MB_ICONSTOP "` + stuck + `" /SD IDOK
  SetErrorLevel 2
  Quit
  done:
  Pop $2
  Pop $1
  Pop $0
FunctionEnd

`)
	}
	return out.String()
}

func installerScript(p paths, version, out, icon, header, welcome string) (string, error) {
	native := filepath.Join(p.native, "windows-amd64")
	files := []string{"one2shell.exe", "ghostty-vt.dll", "icon.png", "demo.cmd", "o2s.cmd", ".mygo-files"}
	var fileCommands strings.Builder
	for _, name := range files {
		path := filepath.Join(native, name)
		if err := requireFile(path); err != nil {
			return "", err
		}
		fmt.Fprintf(&fileCommands, "  File \"%s\"\n", nsisPath(path))
	}
	var script strings.Builder
	script.WriteString(`Unicode true
ManifestDPIAware true
SetCompressor /SOLID lzma
Name "one2shell"
OutFile "` + nsisPath(out) + `"
InstallDir "$LOCALAPPDATA\Programs\one2shell"
InstallDirRegKey HKCU "` + installerUninstallKey + `" "InstallLocation"
RequestExecutionLevel user
BrandingText "one2shell"
ShowInstDetails nevershow
AutoCloseWindow false

!define MUI_ICON "` + nsisPath(icon) + `"
!define MUI_UNICON "` + nsisPath(icon) + `"
!define MUI_ABORTWARNING
!define MUI_ABORTWARNING_TEXT "确定要取消安装 one2shell 吗？"
!define MUI_ABORTWARNING_SUBTEXT "安装尚未完成，你可以稍后重新运行安装程序。"
!define MUI_BGCOLOR "131522"
!define MUI_TEXTCOLOR "F2F3F7"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "` + nsisPath(header) + `"
!define MUI_WELCOMEFINISHPAGE_BITMAP "` + nsisPath(welcome) + `"
!define MUI_WELCOMEPAGE_TITLE "安装 one2shell"
!define MUI_WELCOMEPAGE_TITLE_3LINES
!define MUI_WELCOMEPAGE_TEXT "一款原生桌面终端。$\r$\n$\r$\n主会话继续交互，长期任务收进右侧栏；查看每个任务的独立输出，并且只停止选中的任务。$\r$\n$\r$\n点击「下一步」继续。"
!define MUI_INSTFILESPAGE_COLORS "F2F3F7 131522"
!define MUI_INSTFILESPAGE_PROGRESSBAR "smooth"
!define MUI_FINISHPAGE_TITLE "one2shell 安装完成"
!define MUI_FINISHPAGE_TITLE_3LINES
!define MUI_FINISHPAGE_TEXT "one2shell 已安装到你的电脑。$\r$\n$\r$\n现在可以启动 one2shell，开始使用原生终端和任务侧栏。"
!define MUI_FINISHPAGE_RUN "$INSTDIR\one2shell.exe"
!define MUI_FINISHPAGE_RUN_TEXT "运行 one2shell"
!define MUI_FINISHPAGE_SHOWREADME
!define MUI_FINISHPAGE_SHOWREADME_TEXT "创建桌面快捷方式"
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION CreateDesktopShortcut
!define MUI_FINISHPAGE_NOREBOOTSUPPORT

!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "nsDialogs.nsh"
!include "LogicLib.nsh"

Var DirRequest
Var DirBrowse

!insertmacro MUI_PAGE_WELCOME
Page custom DirectoryShow DirectoryLeave
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

Function DirectoryShow
  !insertmacro MUI_HEADER_TEXT "选择安装位置" "one2shell 只需要当前用户权限，不会写入系统目录。"
  nsDialogs::Create 1044
  Pop $0
  SetCtlColors $0 "F2F3F7" "131522"
  ${NSD_CreateLabel} 0 12u 100% 24u "one2shell 会安装到下面的文件夹。所有文件只写入当前用户目录，不会改动系统设置。"
  Pop $1
  SetCtlColors $1 "AEB4C7" "131522"
  ${NSD_CreateLabel} 0 48u 100% 12u "安装到："
  Pop $1
  SetCtlColors $1 "F2F3F7" "131522"
  ${NSD_CreateDirRequest} 0 64u 252u 14u "$INSTDIR"
  Pop $DirRequest
  SetCtlColors $DirRequest "F2F3F7" "1B1E2E"
  ${NSD_CreateBrowseButton} 258u 63u 46u 15u "浏览..."
  Pop $DirBrowse
  ${NSD_OnClick} $DirBrowse DirectoryBrowse
  nsDialogs::Show
FunctionEnd

Function DirectoryBrowse
  Pop $0
  ${NSD_GetText} $DirRequest $1
  nsDialogs::SelectFolderDialog "选择 one2shell 的安装位置" "$1"
  Pop $2
  ${If} $2 != error
    ${NSD_SetText} $DirRequest $2
  ${EndIf}
FunctionEnd

Function DirectoryLeave
  ${NSD_GetText} $DirRequest $INSTDIR
  ${If} $INSTDIR == ""
    StrCpy $INSTDIR "$LOCALAPPDATA\Programs\one2shell"
  ${EndIf}
  Call OwnFolder
FunctionEnd

Function OwnFolder
  Push $0
  ReadRegStr $0 HKCU "` + installerUninstallKey + `" "InstallLocation"
  StrCmp $0 $INSTDIR done
  ${GetFileName} $INSTDIR $0
  StrCmp $0 "one2shell" done
  ${DirState} $INSTDIR $0
  StrCmp $0 1 0 done
  StrCpy $INSTDIR "$INSTDIR\one2shell"
  done:
  Pop $0
FunctionEnd

Function CreateDesktopShortcut
  SetOutPath "$INSTDIR"
  CreateShortCut "$DESKTOP\one2shell.lnk" "$INSTDIR\one2shell.exe"
FunctionEnd

` + nsisCloseApp() + `
Section "安装"
  Push "$INSTDIR"
  Call CloseApp
  SetOutPath "$INSTDIR"
` + fileCommands.String() + `  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortCut "$SMPROGRAMS\one2shell.lnk" "$INSTDIR\one2shell.exe"
  WriteRegStr HKCU "` + installerUninstallKey + `" "DisplayName" "one2shell"
  WriteRegStr HKCU "` + installerUninstallKey + `" "DisplayVersion" "` + version + `"
  WriteRegStr HKCU "` + installerUninstallKey + `" "DisplayIcon" '"$INSTDIR\one2shell.exe"'
  WriteRegStr HKCU "` + installerUninstallKey + `" "Publisher" "xmszm"
  WriteRegStr HKCU "` + installerUninstallKey + `" "InstallLocation" '"$INSTDIR"'
  WriteRegStr HKCU "` + installerUninstallKey + `" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "` + installerUninstallKey + `" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "` + installerUninstallKey + `" "NoModify" 1
  WriteRegDWORD HKCU "` + installerUninstallKey + `" "NoRepair" 1
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\App Paths\one2shell.exe" "" "$INSTDIR\one2shell.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\App Paths\one2shell.exe" "Path" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\App Paths\o2s.exe" "" "$INSTDIR\one2shell.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\App Paths\o2s.exe" "Path" "$INSTDIR"
SectionEnd

Function un.DeleteShortcut
  Exch $0
  Push $1
  StrCpy $1 50
  retry:
    ClearErrors
    Delete $0
    IfErrors 0 done
    IntOp $1 $1 - 1
    IntCmp $1 0 done
    Sleep 100
    Goto retry
  done:
  Pop $1
  Pop $0
FunctionEnd

Section "Uninstall"
  Push "$INSTDIR"
  Call un.CloseApp
  Push "$SMPROGRAMS\one2shell.lnk"
  Call un.DeleteShortcut
  Push "$DESKTOP\one2shell.lnk"
  Call un.DeleteShortcut
  DeleteRegKey HKCU "` + installerUninstallKey + `"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "app.one2shell.desktop"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run" "app.one2shell.desktop"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\App Paths\one2shell.exe"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\App Paths\o2s.exe"
  RMDir /r "$INSTDIR"
SectionEnd
`)
	return script.String(), nil
}

// buildInstaller replaces MyGo's default NSIS installer with the branded
// Chinese installer generated here. MyGo still writes update archives,
// manifests and install.ps1; only the setup executable is replaced.
func buildInstaller(p paths, version string) error {
	tool := findMakensis()
	if tool == "" {
		return errors.New("makensis not found; install NSIS to build the Windows installer")
	}
	work, err := os.MkdirTemp("", "one2shell-installer-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	icon, header, welcome, err := renderInstallerAssets(p, version, work)
	if err != nil {
		return err
	}
	out := filepath.Join(p.native, "windows-amd64", fmt.Sprintf("one2shell-setup-%s-amd64.exe", version))
	script, err := installerScript(p, version, out, icon, header, welcome)
	if err != nil {
		return err
	}
	nsi := filepath.Join(work, "installer.nsi")
	// NSIS reads a script without a BOM as ANSI; write UTF-8 with BOM.
	if err := os.WriteFile(nsi, append([]byte{0xEF, 0xBB, 0xBF}, []byte(script)...), 0o644); err != nil {
		return err
	}
	_ = os.Remove(out)
	cmd := exec.Command(tool, "-V2", nsi)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("makensis custom installer: %w", err)
	}
	if _, err := os.Stat(out); err != nil {
		return fmt.Errorf("custom installer was not produced: %w", err)
	}
	fmt.Printf("Built custom installer %s\n", filepath.Base(out))
	return nil
}

// buildNativeSetup wraps the NSIS silent installer in the animated MyGo
// setup UI. The resulting executable replaces the setup file in build/native.
func buildNativeSetup(p paths, version string) error {
	payload := filepath.Join(p.app, "cmd", "setup", "payload")
	if err := os.MkdirAll(payload, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(payload)
	setup := filepath.Join(p.native, "windows-amd64", fmt.Sprintf("one2shell-setup-%s-amd64.exe", version))
	if err := copyFile(setup, filepath.Join(payload, "setup.exe"), 0o755); err != nil {
		return err
	}
	if err := copyFile(filepath.Join(p.app, "resources", "icon.png"), filepath.Join(payload, "icon.png"), 0o644); err != nil {
		return err
	}
	if err := copyFile(filepath.Join(p.app, "brand", "JetBrainsMono-Regular.ttf"), filepath.Join(payload, "font.ttf"), 0o644); err != nil {
		return err
	}
	out := filepath.Join(p.native, "windows-amd64", fmt.Sprintf("one2shell-setup-%s-amd64.exe", version))
	tmp := out + ".tmp"
	args := []string{"build", "-tags", "setup", "-trimpath", "-ldflags", "-H=windowsgui -s -w", "-o", tmp, "./cmd/setup"}
	if err := runCmd(p.app, []string{"GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0"}, "go", args...); err != nil {
		return fmt.Errorf("build animated setup: %w", err)
	}
	if err := os.Rename(tmp, out); err != nil {
		return err
	}
	fmt.Printf("Built animated installer %s\n", filepath.Base(out))
	return nil
}
