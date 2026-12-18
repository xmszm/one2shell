package main

import (
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed licenses/ghostty-MIT.txt
var licenseFS embed.FS

var (
	versionRE = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	dirMode   = fs.FileMode(0755)
	fileMode  = fs.FileMode(0644)
)

const (
	windowsPlatform = "windows/amd64"
	macosPlatform   = "darwin/amd64"
	windowsSuffix   = "windows-x64"
	macosSuffix     = "macos-intel"
)

type paths struct {
	root      string
	app       string
	build     string
	native    string
	release   string
	stage     string
	readme    string
	changelog string
}

func findRoot() (paths, error) {
	wd, err := os.Getwd()
	if err != nil {
		return paths{}, err
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "app", "mygo.json")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "research", "go.mod")); err == nil {
				return makePaths(dir), nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return paths{}, errors.New("repo root not found (need app/mygo.json and research/go.mod)")
		}
		dir = parent
	}
}

func makePaths(root string) paths {
	build := filepath.Join(root, "build")
	return paths{
		root:      root,
		app:       filepath.Join(root, "app"),
		build:     build,
		native:    filepath.Join(build, "native"),
		release:   filepath.Join(build, "release"),
		stage:     filepath.Join(build, "stage"),
		readme:    filepath.Join(root, "README.md"),
		changelog: filepath.Join(root, "CHANGELOG.md"),
	}
}

func readVersion(p paths) (string, error) {
	data, err := os.ReadFile(filepath.Join(p.app, "mygo.json"))
	if err != nil {
		return "", err
	}
	var cfg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return "", err
	}
	if !versionRE.MatchString(cfg.Version) {
		return "", fmt.Errorf("app/mygo.json: invalid version %q, expected X.Y.Z", cfg.Version)
	}
	return cfg.Version, nil
}

func bumpVersion(p paths, current, part string) (string, error) {
	nums := versionRE.FindStringSubmatch(current)
	major, _ := strconv.Atoi(nums[1])
	minor, _ := strconv.Atoi(nums[2])
	patch, _ := strconv.Atoi(nums[3])
	switch part {
	case "patch":
		patch++
	case "minor":
		minor++
		patch = 0
	case "major":
		major++
		minor, patch = 0, 0
	default:
		return "", errors.New("--bump expects patch, minor or major")
	}
	next := fmt.Sprintf("%d.%d.%d", major, minor, patch)
	file := filepath.Join(p.app, "mygo.json")
	text, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`("version":\s*")[^"]+(")`)
	if len(re.FindAllIndex(text, -1)) != 1 {
		return "", errors.New("app/mygo.json: version field not found")
	}
	updated := re.ReplaceAllString(string(text), "${1}"+next+"${2}")
	var check map[string]any
	if err := json.Unmarshal([]byte(updated), &check); err != nil {
		return "", err
	}
	if err := os.WriteFile(file, []byte(updated), fileMode); err != nil {
		return "", err
	}
	fmt.Printf("app/mygo.json: version %s -> %s\n", current, next)
	return next, nil
}

func syncReadme(p paths, version string) error {
	text, err := os.ReadFile(p.readme)
	if err != nil {
		return err
	}
	original := strings.ReplaceAll(string(text), "\r\n", "\n")
	patterns := []struct {
		re   *regexp.Regexp
		repl string
	}{
		{regexp.MustCompile("当前为 `[0-9]+\\.[0-9]+\\.[0-9]+` 预览版"), fmt.Sprintf("当前为 `%s` 预览版", version)},
		{regexp.MustCompile(`one2shell-[0-9]+\.[0-9]+\.[0-9]+-windows-x64\.zip`), fmt.Sprintf("one2shell-%s-windows-x64.zip", version)},
		{regexp.MustCompile(`one2shell-[0-9]+\.[0-9]+\.[0-9]+-macos-intel\.zip`), fmt.Sprintf("one2shell-%s-macos-intel.zip", version)},
	}
	current := original
	for _, item := range patterns {
		matches := item.re.FindAllString(current, -1)
		if len(matches) != 1 {
			return fmt.Errorf("README.md: expected one version reference matching %s, found %d", item.re.String(), len(matches))
		}
		current = item.re.ReplaceAllString(current, item.repl)
	}
	optional := []struct {
		re   *regexp.Regexp
		repl string
	}{
		{regexp.MustCompile(`one2shell-setup-[0-9]+\.[0-9]+\.[0-9]+-amd64\.exe`), fmt.Sprintf("one2shell-setup-%s-amd64.exe", version)},
		{regexp.MustCompile(`one2shell-[0-9]+\.[0-9]+\.[0-9]+-amd64\.dmg`), fmt.Sprintf("one2shell-%s-amd64.dmg", version)},
	}
	for _, item := range optional {
		if item.re.MatchString(current) {
			current = item.re.ReplaceAllString(current, item.repl)
		}
	}
	if current != original {
		if err := os.WriteFile(p.readme, []byte(current), fileMode); err != nil {
			return err
		}
		fmt.Printf("README.md: version references updated to %s\n", version)
	}
	return nil
}

func changelogPattern(version string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^## \[?` + regexp.QuoteMeta(version) + `\]?(?:\s|$)`)
}

func ensureChangelogSection(p paths, version string) error {
	data, err := os.ReadFile(p.changelog)
	if err != nil {
		return errors.New("CHANGELOG.md is missing")
	}
	if !changelogPattern(version).Match(data) {
		return fmt.Errorf("CHANGELOG.md: add a \"## [%s] - YYYY-MM-DD\" section for this version", version)
	}
	return nil
}

func addChangelogSection(p paths, version string) error {
	data, err := os.ReadFile(p.changelog)
	if err != nil {
		return errors.New("CHANGELOG.md is missing")
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if changelogPattern(version).MatchString(text) {
		return nil
	}
	entry := fmt.Sprintf("## [%s] - %s\n\n- 待补充\n\n", version, time.Now().Format("2006-01-02"))
	idx := regexp.MustCompile(`(?m)^## `).FindStringIndex(text)
	if idx == nil {
		if !strings.HasSuffix(text, "\n\n") {
			text = strings.TrimRight(text, "\n") + "\n\n"
		}
		text += entry
	} else {
		head := strings.TrimRight(text[:idx[0]], "\n") + "\n\n"
		text = head + entry + text[idx[0]:]
	}
	if err := os.WriteFile(p.changelog, []byte(text), fileMode); err != nil {
		return err
	}
	fmt.Printf("CHANGELOG.md: added placeholder section for %s\n", version)
	return nil
}

func runCmd(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func output(dir string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func buildNative(p paths, upload bool) error {
	// MyGo replaces each platform directory atomically, so old outputs do not
	// need removing here; a running executable in build/native must not break
	// packaging before MyGo gets a chance to report or replace it.
	args := []string{"tool", "mygo", "build",
		"-platform", windowsPlatform + "," + macosPlatform,
		"-skip-notarize", "-o", p.native}
	if runtime.GOOS != "darwin" {
		// The disk image needs macOS; MyGo skips it elsewhere.
		args = append(args, "-skip-dmg")
	}
	if upload {
		args = append(args, "-upload")
	}
	return runCmd(p.app, nil, "go", args...)
}

func copyFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), dirMode); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return copyFile(path, target, info.Mode().Perm())
	})
}

func requireFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("missing packaged file: %s", path)
	}
	if info.IsDir() {
		return fmt.Errorf("packaged path is a directory: %s", path)
	}
	if info.Size() == 0 {
		return fmt.Errorf("empty packaged file: %s", path)
	}
	return nil
}

type noticeSection struct {
	title string
	text  string
}

func readLicenseDir(folder string) ([]string, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if strings.HasPrefix(lower, "license") || strings.HasPrefix(lower, "notice") ||
			strings.HasPrefix(lower, "copying") || strings.HasPrefix(lower, "copyright") {
			files = append(files, entry.Name())
		}
	}
	sort.Strings(files)
	return files, nil
}

func writeNotices(out, binary string, p paths) error {
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		return fmt.Errorf("read build info from %s: %w", binary, err)
	}
	var sections []noticeSection
	goroot, err := output(p.app, "go", "env", "GOROOT")
	if err != nil {
		return err
	}
	goLicense, err := os.ReadFile(filepath.Join(goroot, "LICENSE"))
	if err != nil {
		return err
	}
	ofl, err := os.ReadFile(filepath.Join(p.app, "brand", "OFL.txt"))
	if err != nil {
		return err
	}
	ghostty, err := licenseFS.ReadFile("licenses/ghostty-MIT.txt")
	if err != nil {
		return err
	}
	sections = append(sections,
		noticeSection{"Go", string(goLicense)},
		noticeSection{"JetBrains Mono", string(ofl)},
		noticeSection{"Ghostty", string(ghostty)},
	)
	seen := map[string]bool{}
	var mods []struct{ path, version string }
	for _, dep := range info.Deps {
		if dep == nil || dep.Path == "" || dep.Path == "one2shell" || dep.Path == "one2shell/research" || seen[dep.Path] {
			continue
		}
		ver := dep.Version
		if dep.Replace != nil && dep.Replace.Path == dep.Path && dep.Replace.Version != "" {
			ver = dep.Replace.Version
		}
		seen[dep.Path] = true
		mods = append(mods, struct{ path, version string }{dep.Path, ver})
	}
	sort.Slice(mods, func(i, j int) bool { return mods[i].path < mods[j].path })
	for _, mod := range mods {
		if mod.version == "" || mod.version == "(devel)" {
			// Local replace modules ship with the app; their license files are handled elsewhere.
			continue
		}
		dir, err := output(p.app, "go", "list", "-m", "-f", "{{.Dir}}", mod.path+"@"+mod.version)
		if err != nil {
			return fmt.Errorf("resolve module %s: %w", mod.path, err)
		}
		files, err := readLicenseDir(dir)
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return fmt.Errorf("missing license for %s", mod.path)
		}
		for _, name := range files {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return err
			}
			sections = append(sections, noticeSection{mod.path + "/" + name, string(data)})
		}
	}
	var b strings.Builder
	for i, section := range sections {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(section.title)
		b.WriteString("\n\n")
		b.WriteString(strings.TrimRight(section.text, "\n"))
		b.WriteString("\n")
	}
	if err := os.MkdirAll(filepath.Dir(out), dirMode); err != nil {
		return err
	}
	if err := os.WriteFile(out, []byte(b.String()), fileMode); err != nil {
		return err
	}
	fmt.Printf("%s: %d notices\n", out, len(sections))
	return nil
}

func packagedReadme(version string, p paths) (string, error) {
	text, err := os.ReadFile(p.readme)
	if err != nil {
		return "", err
	}
	s := strings.ReplaceAll(string(text), "\r\n", "\n")
	startMarker := "<p align=\"center\">\n  <picture>"
	start := strings.Index(s, startMarker)
	if start >= 0 {
		endMarker := "</p>\n\n<h1 align=\"center\">one2shell</h1>\n\n"
		end := strings.Index(s[start:], endMarker)
		if end < 0 {
			return "", errors.New("README.md: logo block not found")
		}
		s = s[:start] + "# one2shell\n\n" + s[start+end+len(endMarker):]
	} else if !strings.HasPrefix(s, "# one2shell\n") {
		return "", errors.New("README.md: unexpected header")
	}
	if strings.Contains(s, "mark-light.svg") {
		return "", errors.New("README logo block was not rewritten for packaging")
	}
	if !strings.Contains(s, fmt.Sprintf("one2shell-%s-windows-x64.zip", version)) {
		return "", errors.New("README for packaging does not match mygo.json version")
	}
	return s, nil
}

func stageWindows(version string, p paths, folder string) error {
	if err := os.MkdirAll(folder, dirMode); err != nil {
		return err
	}
	src := filepath.Join(p.native, "windows-amd64")
	for _, name := range []string{"one2shell.exe", "ghostty-vt.dll", "icon.png", "demo.cmd", ".mygo-files"} {
		info, err := os.Stat(filepath.Join(src, name))
		if err != nil {
			return err
		}
		if err := copyFile(filepath.Join(src, name), filepath.Join(folder, name), info.Mode().Perm()); err != nil {
			return err
		}
	}
	if err := writeNotices(filepath.Join(folder, "NOTICE.txt"), filepath.Join(folder, "one2shell.exe"), p); err != nil {
		return err
	}
	readme, err := packagedReadme(version, p)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(folder, "README.md"), []byte(readme), fileMode); err != nil {
		return err
	}
	for _, name := range []string{"one2shell.exe", "ghostty-vt.dll", "icon.png", "demo.cmd", ".mygo-files", "README.md", "NOTICE.txt"} {
		if err := requireFile(filepath.Join(folder, name)); err != nil {
			return err
		}
	}
	return nil
}

func stageMacOS(version string, p paths, folder string) error {
	if err := os.MkdirAll(folder, dirMode); err != nil {
		return err
	}
	src := filepath.Join(p.native, "darwin-amd64", "one2shell.app")
	if _, err := os.Stat(src); err != nil {
		return err
	}
	dst := filepath.Join(folder, "one2shell.app")
	if err := copyTree(src, dst); err != nil {
		return err
	}
	bundle := filepath.Join(dst, "Contents")
	plist, err := os.ReadFile(filepath.Join(bundle, "Info.plist"))
	if err != nil {
		return err
	}
	if !strings.Contains(string(plist), "<key>CFBundleShortVersionString</key>") || !strings.Contains(string(plist), "<string>"+version+"</string>") {
		return errors.New("macOS bundle version differs from app/mygo.json")
	}
	if err := writeNotices(filepath.Join(folder, "NOTICE.txt"), filepath.Join(bundle, "MacOS", "one2shell"), p); err != nil {
		return err
	}
	readme, err := packagedReadme(version, p)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(folder, "README.md"), []byte(readme), fileMode); err != nil {
		return err
	}
	for _, name := range []string{"MacOS/one2shell", "Info.plist", "Resources/libghostty-vt.dylib", "Resources/AppIcon.icns", "Resources/icon.png"} {
		if err := requireFile(filepath.Join(bundle, name)); err != nil {
			return err
		}
	}
	return nil
}

// releaseInstallers returns the native installer artifacts MyGo built:
// the Windows setup executable and the macOS disk image when available.
func releaseInstallers(p paths) ([]string, error) {
	var files []string
	dirs := []struct {
		dir      string
		contains string
		suffix   string
	}{
		{filepath.Join(p.native, "windows-amd64"), "-setup-", ".exe"},
		{filepath.Join(p.native, "darwin-amd64"), "", ".dmg"},
	}
	for _, item := range dirs {
		entries, err := os.ReadDir(item.dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if !strings.HasSuffix(strings.ToLower(name), item.suffix) {
				continue
			}
			if item.contains != "" && !strings.Contains(name, item.contains) {
				continue
			}
			files = append(files, filepath.Join(item.dir, name))
		}
	}
	sort.Strings(files)
	return files, nil
}

func copyInstallers(p paths) ([]string, error) {
	files, err := releaseInstallers(p)
	if err != nil {
		return nil, err
	}
	var copied []string
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			return nil, err
		}
		dst := filepath.Join(p.release, filepath.Base(file))
		if err := copyFile(file, dst, info.Mode().Perm()); err != nil {
			return nil, err
		}
		copied = append(copied, dst)
	}
	return copied, nil
}

func zipFolder(source, archive string) error {
	if err := os.MkdirAll(filepath.Dir(archive), dirMode); err != nil {
		return err
	}
	out, err := os.Create(archive)
	if err != nil {
		return err
	}
	zw := zipWriter(out)
	var files []string
	err = filepath.WalkDir(source, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		out.Close()
		return err
	}
	sort.Strings(files)
	for _, file := range files {
		rel, err := filepath.Rel(source, file)
		if err != nil {
			out.Close()
			return err
		}
		info, err := os.Stat(file)
		if err != nil {
			out.Close()
			return err
		}
		header, err := zipFileHeader("one2shell/"+filepath.ToSlash(rel), info)
		if err != nil {
			out.Close()
			return err
		}
		w, err := zw.CreateHeader(header)
		if err != nil {
			out.Close()
			return err
		}
		in, err := os.Open(file)
		if err != nil {
			out.Close()
			return err
		}
		_, copyErr := io.Copy(w, in)
		in.Close()
		if copyErr != nil {
			out.Close()
			return copyErr
		}
	}
	if err := zw.Close(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func extractZip(archive, dest string) error {
	zr, err := openZip(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, file := range zr.File {
		name := file.Name
		clean := filepath.Clean(name)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			return fmt.Errorf("unsafe zip path: %s", name)
		}
		target := filepath.Join(dest, clean)
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, dirMode); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), dirMode); err != nil {
			return err
		}
		rc, err := file.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, file.Mode().Perm())
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		rc.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func runSmoke(archive string) error {
	tmp, err := os.MkdirTemp("", "one2shell-smoke-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := extractZip(archive, tmp); err != nil {
		return err
	}
	exe := filepath.Join(tmp, "one2shell", "one2shell.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--smoke")
	cmd.Dir = tmp
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("smoke test failed for %s: %v\n%s", filepath.Base(archive), err, out)
	}
	if !strings.Contains(string(out), "smoke: stopped A; B still active; detail returned to list") {
		return fmt.Errorf("smoke test output unexpected for %s:\n%s", filepath.Base(archive), out)
	}
	fmt.Println("Smoke test passed:", filepath.Base(archive))
	return nil
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// refreshNativeChecksums updates MyGo's SHA256SUMS after the custom setup
// executable replaced the default installer, so install.ps1 accepts it.
func refreshNativeChecksums(p paths, version string) (string, error) {
	path := filepath.Join(p.native, "SHA256SUMS")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", nil // no checksums file (no updates key and no installer)
	}
	setup := fmt.Sprintf("one2shell-setup-%s-amd64.exe", version)
	digest, err := sha256File(filepath.Join(p.native, "windows-amd64", setup))
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	found := false
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == setup {
			lines[i] = digest + "  " + setup
			found = true
		}
	}
	if !found {
		lines = append(lines, digest+"  "+setup)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), fileMode); err != nil {
		return "", err
	}
	return path, nil
}

func uploadTarget(p paths, version string) (string, string, error) {
	data, err := os.ReadFile(filepath.Join(p.app, "mygo.json"))
	if err != nil {
		return "", "", err
	}
	var cfg struct {
		Updates *struct {
			GitHub    string `json:"github"`
			TagPrefix string `json:"tagPrefix"`
		} `json:"updates"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return "", "", err
	}
	if cfg.Updates == nil || cfg.Updates.GitHub == "" {
		return "", "", errors.New("app/mygo.json: updates.github is required for --upload")
	}
	prefix := cfg.Updates.TagPrefix
	if prefix == "" {
		prefix = "v"
	}
	return cfg.Updates.GitHub, prefix + version, nil
}

func run() error {
	p, err := findRoot()
	if err != nil {
		return err
	}
	bump := flag.String("bump", "", "bump version: patch, minor or major")
	skipBuild := flag.Bool("skip-build", false, "reuse build/native")
	upload := flag.Bool("upload", false, "build with MYGO_UPDATER_PRIVATE_KEY and upload zips to the draft GitHub release")
	smoke := flag.Bool("smoke", false, "extract the Windows zip and run --smoke")
	printVersion := flag.Bool("print-version", false, "print the app/mygo.json version and exit")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: go run ./cmd/package [--bump patch|minor|major] [--skip-build] [--upload] [--smoke] [--print-version]\n\n")
		fmt.Fprintf(flag.CommandLine.Output(), "app/mygo.json is the single version source. Packaging syncs README.md and CHANGELOG.md version references, builds with `go tool mygo build`, and regenerates build/release.\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %v", flag.Args())
	}
	version, err := readVersion(p)
	if err != nil {
		return err
	}
	if *printVersion {
		fmt.Println(version)
		return nil
	}
	if *bump != "" {
		if *bump != "patch" && *bump != "minor" && *bump != "major" {
			return errors.New("--bump expects patch, minor or major")
		}
		version, err = bumpVersion(p, version, *bump)
		if err != nil {
			return err
		}
		if err := addChangelogSection(p, version); err != nil {
			return err
		}
	}
	if err := syncReadme(p, version); err != nil {
		return err
	}
	if err := ensureChangelogSection(p, version); err != nil {
		return err
	}
	if !*skipBuild {
		if err := buildNative(p, *upload); err != nil {
			return err
		}
		if err := buildInstaller(p, version); err != nil {
			return err
		}
		if err := buildNativeSetup(p, version); err != nil {
			return err
		}
		if _, err := refreshNativeChecksums(p, version); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(p.release); err != nil {
		return err
	}
	if err := os.RemoveAll(p.stage); err != nil {
		return err
	}
	if *skipBuild {
		if _, err := os.Stat(p.native); err != nil {
			return fmt.Errorf("build/native is missing; run without --skip-build first")
		}
	}
	if err := os.MkdirAll(p.release, dirMode); err != nil {
		return err
	}
	var archives []string
	for _, item := range []struct {
		name   string
		stage  func(string, paths, string) error
		suffix string
	}{
		{"windows", stageWindows, windowsSuffix},
		{"macos", stageMacOS, macosSuffix},
	} {
		folder := filepath.Join(p.stage, item.suffix)
		if err := item.stage(version, p, folder); err != nil {
			return err
		}
		archive := filepath.Join(p.release, fmt.Sprintf("one2shell-%s-%s.zip", version, item.suffix))
		if err := zipFolder(folder, archive); err != nil {
			return err
		}
		archives = append(archives, archive)
	}
	if err := os.RemoveAll(p.stage); err != nil {
		return err
	}
	installers, err := copyInstallers(p)
	if err != nil {
		return err
	}
	sums := filepath.Join(p.release, "SHA256SUMS.txt")
	var lines strings.Builder
	for _, archive := range append(archives, installers...) {
		digest, err := sha256File(archive)
		if err != nil {
			return err
		}
		lines.WriteString(digest + "  " + filepath.Base(archive) + "\n")
	}
	if err := os.WriteFile(sums, []byte(lines.String()), fileMode); err != nil {
		return err
	}
	for _, item := range append(append(archives, installers...), sums) {
		info, err := os.Stat(item)
		if err != nil {
			return err
		}
		fmt.Printf("%s  %.1f MB\n", filepath.ToSlash(mustRel(p.root, item)), float64(info.Size())/1024/1024)
	}
	if *upload {
		repo, tag, err := uploadTarget(p, version)
		if err != nil {
			return err
		}
		args := []string{"release", "upload", tag, "--repo", repo, "--clobber"}
		uploadFiles := append(append(archives, installers...), sums)
		if nativeSums, err := refreshNativeChecksums(p, version); err == nil && nativeSums != "" {
			uploadFiles = append(uploadFiles, nativeSums)
		}
		args = append(args, uploadFiles...)
		if err := runCmd(p.root, nil, "gh", args...); err != nil {
			return err
		}
		fmt.Printf("Uploaded packages to draft release %s of %s\n", tag, repo)
	}
	if *smoke {
		archive := archives[0]
		for _, item := range archives {
			if strings.Contains(filepath.Base(item), "windows-x64") {
				archive = item
			}
		}
		if err := runSmoke(archive); err != nil {
			return err
		}
	}
	return nil
}

func mustRel(base, path string) string {
	rel, err := filepath.Rel(base, path)
	if err != nil {
		return path
	}
	return rel
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "package:", err)
		os.Exit(1)
	}
}
