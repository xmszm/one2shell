//go:build setup

package main

import (
	_ "embed"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed payload/setup.exe
var setupPayload []byte

//go:embed payload/icon.png
var iconPNG []byte

//go:embed payload/font.ttf
var fontTTF []byte

var (
	logo, _ = ui.DecodeBitmap(iconPNG)
	fill    = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	grow    = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
)

func enter(px float32) s.Attr {
	return s.Of(
		s.Enter(s.Y(px), s.Opacity(.04)),
		s.Exit(s.Y(-px*.6), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut},
			Opacity:      true,
			Pose:         true,
			Colors:       true,
			ExitDuration: 140 * time.Millisecond,
		}),
	)
}

func hoverAnim() s.Attr {
	return ui.Animate(&ui.Transition{Animation: ui.Snappy})
}

type installer struct {
	win       *mygo.Window
	page      *ui.Signal[int]
	dir       *ui.Signal[string]
	installed *ui.Signal[string]
	status    *ui.Signal[string]
	errText   *ui.Signal[string]
	desktop   *ui.Signal[bool]
	busy      *ui.Signal[bool]
	oldVer    *ui.Signal[string]
	oldFound  *ui.Signal[bool]
}

func defaultDir() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		if home, err := os.UserHomeDir(); err == nil {
			local = filepath.Join(home, "AppData", "Local")
		}
	}
	return filepath.Join(local, "Programs", "one2shell")
}

func newInstaller() *installer {
	dir, ver, found := detectInstalled()
	if !found {
		dir = defaultDir()
	}
	return &installer{
		page:      ui.NewSignal(0),
		dir:       ui.NewSignal(dir),
		installed: ui.NewSignal(""),
		status:    ui.NewSignal(""),
		errText:   ui.NewSignal(""),
		desktop:   ui.NewSignal(true),
		busy:      ui.NewSignal(false),
		oldVer:    ui.NewSignal(ver),
		oldFound:  ui.NewSignal(found),
	}
}

func (in *installer) close() {
	if in.busy.Peek() {
		return
	}
	mygo.App.Quit()
}

func (in *installer) browse() {
	if in.busy.Peek() {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Directory: true, Parent: in.win})
		if err != nil || len(paths) == 0 {
			return
		}
		in.win.Update(func() {
			if !in.busy.Peek() {
				in.dir.Set(paths[0])
			}
		})
	}()
}

func (in *installer) start() {
	if in.busy.Peek() {
		return
	}
	dir := strings.TrimSpace(in.dir.Peek())
	if dir == "" {
		dir = defaultDir()
	}
	in.busy.Set(true)
	in.page.Set(1)
	in.status.Set("正在准备安装…")
	in.errText.Set("")
	go func() {
		err := in.install(dir)
		in.win.Update(func() {
			in.busy.Set(false)
			if err != nil {
				in.errText.Set(err.Error())
				in.page.Set(3)
				return
			}
			in.installed.Set(dir)
			in.page.Set(2)
		})
	}()
}

func runPowerShell(script string, env ...string) error {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("powershell: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (in *installer) install(dir string) error {
	if len(setupPayload) == 0 {
		return errors.New("安装载荷缺失")
	}
	tmp, err := os.MkdirTemp("", "one2shell-setup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	payload := filepath.Join(tmp, "one2shell-setup.exe")
	if err := os.WriteFile(payload, setupPayload, 0o700); err != nil {
		return err
	}
	in.win.Update(func() { in.status.Set("正在写入程序文件…") })
	cmd := exec.Command(payload, "/S", "/D="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return fmt.Errorf("安装程序退出失败：%v", err)
		}
		return fmt.Errorf("安装程序退出失败：%v\n%s", err, msg)
	}
	exe := filepath.Join(dir, "one2shell.exe")
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("未找到安装后的程序：%s", exe)
	}
	if in.desktop.Peek() {
		in.win.Update(func() { in.status.Set("正在创建桌面快捷方式…") })
		script := `$ws = New-Object -ComObject WScript.Shell
$desktop = [Environment]::GetFolderPath('Desktop')
$lnk = Join-Path $desktop 'one2shell.lnk'
$sc = $ws.CreateShortcut($lnk)
$sc.TargetPath = Join-Path $env:O2S_DIR 'one2shell.exe'
$sc.WorkingDirectory = $env:O2S_DIR
$sc.Save()`
		if err := runPowerShell(script, "O2S_DIR="+dir); err != nil {
			return err
		}
	}
	in.win.Update(func() { in.status.Set("安装完成") })
	return nil
}

func (in *installer) launch() {
	dir := in.installed.Peek()
	if dir == "" {
		dir = defaultDir()
	}
	exe := filepath.Join(dir, "one2shell.exe")
	cmd := exec.Command(exe)
	if err := cmd.Start(); err != nil {
		in.win.Update(func() {
			in.errText.Set(err.Error())
			in.page.Set(3)
		})
		return
	}
	mygo.App.Quit()
}

func (in *installer) view() {
	c := ui.Current()
	c.SetTheme(ui.DarkTheme().WithAccent(s.Hex("#ff9d79")))
	bg := s.Hex("#10121d")
	panel := s.Hex("#171a29")
	text := s.Hex("#f2f3f7")
	muted := s.Hex("#9aa0b4")
	accent := s.Hex("#ff9d79")
	ui.Column().Style(fill, s.Background(bg), s.TextColor(text), s.FontSize(14)).Children(func() {
		ui.Row().DragWindow().Style(s.Height(46), s.Padding(0, 12, 0, 18), s.Gap(8), s.Align(s.Center), s.Background(bg)).Children(func() {
			ui.Image(logo).Style(s.Width(24), s.Height(24))
			ui.Text("one2shell").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(text))
			ui.Text("安装程序").Style(s.FontSize(12), s.TextColor(muted))
			ui.Spacer()
		})
		ui.Box().Style(s.Height(1), s.Background(s.Hex("#262a3d")))
		ui.Box().Style(grow, s.Padding(26, 28, 22, 24)).Children(func() {
			ui.DynamicOn(in.page.Get, func(page int) {
				switch page {
				case 0:
					in.optionsPage(panel, text, muted, accent)
				case 1:
					in.installingPage(text, muted, accent)
				case 2:
					in.donePage(text, muted, accent)
				default:
					in.errorPage(text, muted, accent)
				}
			})
		})
	})
}

func (in *installer) optionsPage(panel, text, muted, accent s.Color) {
	ui.Column().Style(fill, enter(18), s.Gap(0)).Children(func() {
		ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
			ui.Image(logo).Style(s.Width(68), s.Height(68))
			ui.Column().Style(s.Gap(5)).Children(func() {
				ui.Text(func() string {
					if in.oldFound.Get() {
						return "升级 one2shell"
					}
					return "安装 one2shell"
				}).Style(s.FontSize(23), s.FontWeight(s.Bold), s.TextColor(text))
				ui.Text(func() string {
					if in.oldFound.Get() {
						v := in.oldVer.Get()
						if v == "" {
							v = "已有版本"
						}
						return "检测到已安装的 one2shell " + v + " · 将更新到当前版本"
					}
					return "原生桌面终端 · 把会话里的长期任务收进右侧栏"
				}).Style(s.FontSize(13), s.TextColor(muted))
			})
		})
		ui.Box().Style(s.Height(18))
		ui.Show(func() bool { return in.oldFound.Get() }, func() {
			ui.Row().Style(s.Background(s.Hex("#1a2b27")), s.Radius(10), s.Padding(10, 14), s.BorderWidth(1), s.BorderColor(s.Hex("#2f5448")), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("✓").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Hex("#84d7bd")))
				ui.Text(func() string {
					return "已检测到当前电脑已安装 one2shell，安装位置已回显为现有目录"
				}).Style(s.Grow(1), s.FontSize(12), s.TextColor(s.Hex("#bfe8dc")))
			})
			ui.Box().Style(s.Height(12))
		})
		ui.Column().Style(s.Background(panel), s.Radius(12), s.Padding(16, 18), s.Gap(12)).Children(func() {
			ui.Text("安装位置").Style(s.FontSize(12), s.TextColor(muted))
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Grow(1), s.Height(38), s.Background(s.Hex("#10121d")), s.Radius(8), s.Padding(0, 12), s.Align(s.Center)).Children(func() {
					ui.Text(func() string { return in.dir.Get() }).Style(s.Font("JetBrains Mono"), s.FontSize(12), s.SingleLine(true), s.TextColor(text))
				})
				ui.Button("浏览…").Style(s.Height(38), s.Radius(8), hoverAnim()).OnClick(func() { in.browse() })
			})
			ui.Checkbox(in.desktop, "创建桌面快捷方式")
			ui.Text("安装后会注册 Win+R 命令：one2shell 或 o2s").Style(s.FontSize(12), s.TextColor(muted))
		})
		ui.Spacer()
		ui.Row().Style(s.Gap(10), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Button("取消").Style(s.Height(40), s.Padding(0, 20), s.Radius(9), hoverAnim()).OnClick(func() { in.close() })
			ui.PrimaryButton(func() string {
				if in.oldFound.Get() {
					return "升级安装"
				}
				return "安装"
			}).Style(s.Height(40), s.Padding(0, 28), s.Radius(9), s.Background(accent), s.TextColor(s.Hex("#131522")), hoverAnim()).OnClick(func() { in.start() })
		})
	})
}

func (in *installer) installingPage(text, muted, accent s.Color) {
	ui.Column().Style(fill, enter(18), s.Gap(14), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Image(logo).Style(s.Width(74), s.Height(74))
		ui.Text("正在安装 one2shell").Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(text))
		ui.Text(func() string { return in.status.Get() }).Style(s.FontSize(13), s.TextColor(muted))
		ui.Box().Style(s.Width(360), s.Height(22)).Children(func() {
			ui.ProgressBar(-1.0).Label("安装进度").Style(s.Height(7), s.Radius(4), s.Width(s.Fill), s.Background(s.Hex("#242840")))
		})
		ui.Text("正在写入文件并注册卸载项，请稍候…").Style(s.FontSize(12), s.TextColor(muted))
	})
}

func (in *installer) donePage(text, muted, accent s.Color) {
	ui.Column().Style(fill, enter(18), s.Gap(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Box().Style(s.Width(58), s.Height(58), s.Radius(29), s.Background(s.Hex("#20342b")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text("✓").Style(s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(s.Hex("#84d7bd")))
		})
		ui.Text("one2shell 安装完成").Style(s.FontSize(21), s.FontWeight(s.Bold), s.TextColor(text))
		ui.Text(func() string { return "已安装到 " + in.installed.Get() }).Style(s.FontSize(12), s.TextColor(muted))
		ui.Text("可以在 Win+R 中输入 one2shell 或 o2s 启动").Style(s.FontSize(12), s.TextColor(muted))
		ui.Row().Style(s.Gap(10), s.Padding(10, 0, 0, 0)).Children(func() {
			ui.Button("关闭").Style(s.Height(40), s.Padding(0, 20), s.Radius(9), hoverAnim()).OnClick(func() { mygo.App.Quit() })
			ui.PrimaryButton("运行 one2shell").Style(s.Height(40), s.Padding(0, 24), s.Radius(9), s.Background(accent), s.TextColor(s.Hex("#131522")), hoverAnim()).OnClick(func() { in.launch() })
		})
	})
}

func (in *installer) errorPage(text, muted, accent s.Color) {
	ui.Column().Style(fill, enter(18), s.Gap(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text("安装未完成").Style(s.FontSize(21), s.FontWeight(s.Bold), s.TextColor(text))
		ui.Text(func() string { return in.errText.Get() }).Style(s.FontSize(12), s.TextColor(accent), s.BreakAll(true), s.MaxLines(4), s.Width(s.Fill), s.TextAlign(s.Center))
		ui.Row().Style(s.Gap(10), s.Padding(10, 0, 0, 0)).Children(func() {
			ui.Button("关闭").Style(s.Height(40), s.Padding(0, 20), s.Radius(9), hoverAnim()).OnClick(func() { mygo.App.Quit() })
			ui.PrimaryButton("返回重试").Style(s.Height(40), s.Padding(0, 24), s.Radius(9), s.Background(accent), s.TextColor(s.Hex("#131522")), hoverAnim()).OnClick(func() { in.page.Set(0) })
		})
	})
}

func main() {
	mygo.App.SetName("one2shell")
	if err := ui.RegisterFont(fontTTF, "JetBrains Mono"); err != nil {
		log.Println(err)
	}
	in := newInstaller()
	mygo.App.WhenReady(func() {
		in.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "安装 one2shell",
			Width:           640,
			Height:          440,
			MinWidth:        560,
			MinHeight:       400,
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  46,
			BackgroundColor: "#10121d",
			Content:         ui.View(in.view),
		})
		_ = in.win.SetIcon(iconPNG)
	})
	mygo.App.OnWindowAllClosed(func() { mygo.App.Quit() })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
