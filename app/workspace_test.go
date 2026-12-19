package main

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestMenuAndPreferences(t *testing.T) {
	prev, old := cfg, smoke
	smoke = true
	cfg = ui.NewSignal(defaults())
	defer func() { cfg = prev; smoke = old }()
	w := newWorkspace()
	tt := ui.NewTester(w.view, 1280, 800)
	defer tt.Close()
	click := func(name string) {
		t.Helper()
		tt.Advance(250 * time.Millisecond)
		if err := tt.Click(name); err != nil {
			t.Fatalf("%s: %v; %q", name, err, tt.Texts())
		}
		tt.Advance(300 * time.Millisecond)
	}
	click("应用菜单")
	if path := os.Getenv("ONE2SHELL_TEST_MENU_PNG"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for _, label := range []string{"新建窗口", "设置", "退出"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("missing %q: %v", label, tt.Texts())
		}
	}
	click("设置")
	if !w.showSettings.Peek() || !tt.HasText("暮色") {
		t.Fatal("settings did not open", tt.Texts())
	}
	click("通用")
	click("下载加速（gh-proxy.com 镜像）")
	if !cfg.Peek().Accelerate {
		t.Fatal("download acceleration toggle failed")
	}
	click("关闭窗口时最小化到托盘")
	if !cfg.Peek().Tray {
		t.Fatal("tray close toggle failed")
	}
	click("外观")
	click("石墨")
	if cfg.Peek().Theme != 1 {
		t.Fatal("theme selection not applied")
	}
	click("进程管理")
	click("显示进程图标")
	if cfg.Peek().Icons {
		t.Fatal("toggle failed")
	}
	click("应用菜单")
	click("设置")
	if w.page.Peek() != "进程管理" {
		t.Fatal("re-opened a different settings page")
	}
	click("关闭 设置")
	if w.hasSettings.Peek() {
		t.Fatal("settings still present")
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Advance(time.Second)
	if !w.showSettings.Peek() {
		t.Fatal("shortcut failed")
	}
}

func TestHeaderManyTabsKeepsControlsAligned(t *testing.T) {
	prev, old := cfg, smoke
	smoke = true
	cfg = ui.NewSignal(defaults())
	defer func() { cfg = prev; smoke = old }()
	w := newWorkspace()
	var tabs []*tab
	for i := 0; i < 12; i++ {
		tabs = append(tabs, &tab{
			title:  ui.NewSignal(fmt.Sprintf("会话标签 %02d", i)),
			panel:  ui.NewSignal(""),
			jobs:   ui.NewSignalFunc([]*job{}, slices.Equal[[]*job]),
			detail: ui.NewSignal[*job](nil),
		})
	}
	w.tabs.Set(tabs)
	w.current.Set(tabs[len(tabs)-1])
	tt := ui.NewTester(w.view, 900, 500)
	defer tt.Close()
	tt.SetTitleBar(ui.TitleBar{Height: 52, Right: 138, Bottom: 52})
	tt.Advance(300 * time.Millisecond)
	rect, ok := tt.Find("切换进程侧栏")
	if !ok {
		t.Fatal("sidebar toggle missing with many tabs", tt.Texts())
	}
	if rect.W < 30 || rect.H < 30 {
		t.Fatalf("sidebar toggle squeezed: %+v", rect)
	}
	right := rect.X + rect.W
	if right > 900-138 || right < 900-138-12 {
		t.Fatalf("sidebar toggle not beside window controls: %+v", rect)
	}
	if center := rect.Y + rect.H/2; center < 22 || center > 30 {
		t.Fatalf("sidebar toggle not vertically centered in 52px title bar: %+v", rect)
	}
	if err := tt.Click("切换进程侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if tabs[len(tabs)-1].panel.Peek() != "pin" {
		t.Fatalf("sidebar toggle not clickable: %q", tabs[len(tabs)-1].panel.Peek())
	}
}

func TestCloseToTrayPolicy(t *testing.T) {
	prev, old := cfg, smoke
	oldQuit := quitting
	smoke = true
	cfg = ui.NewSignal(defaults())
	defer func() { cfg = prev; smoke = old; quitting = oldQuit }()
	w := newWorkspace()
	if w.closeToTray() {
		t.Fatal("tray close enabled by default")
	}
	p := defaults()
	p.Tray = true
	cfg.Set(p)
	if !w.closeToTray() {
		t.Fatal("tray close setting ignored")
	}
	w.allowClose = true
	if w.closeToTray() {
		t.Fatal("explicit quit should not hide to tray")
	}
	w.allowClose = false
	quitting = true
	if w.closeToTray() {
		t.Fatal("application quit should not hide to tray")
	}
}

func TestSidebarAnimatesOpenAndClosed(t *testing.T) {
	prev, old := cfg, smoke
	smoke = true
	cfg = ui.NewSignal(defaults())
	defer func() { cfg = prev; smoke = old }()
	w := newWorkspace()
	tab1 := &tab{title: ui.NewSignal("main"), panel: ui.NewSignal(""), jobs: ui.NewSignalFunc([]*job{}, slices.Equal[[]*job]), detail: ui.NewSignal[*job](nil)}
	w.tabs.Set([]*tab{tab1})
	w.current.Set(tab1)
	tt := ui.NewTester(w.view, 980, 500)
	defer tt.Close()
	tt.Advance(100 * time.Millisecond)
	if w.sideAnim.Peek() != 0 {
		t.Fatalf("sidebar starts open: %v", w.sideAnim.Peek())
	}
	tab1.panel.Set("pin")
	tt.Advance(40 * time.Millisecond)
	mid := w.sideAnim.Peek()
	if mid <= 0 || mid >= 353 {
		t.Fatalf("sidebar did not animate mid-way: %v", mid)
	}
	if got := w.sideSettledW.Peek(); got != 0 {
		t.Fatalf("main terminal reserved sidebar width during animation: %v", got)
	}
	tt.Advance(300 * time.Millisecond)
	if got := w.sideAnim.Peek(); got < 352 || got > 354 {
		t.Fatalf("sidebar did not finish opening: %v", got)
	}
	if got := w.sideSettledW.Peek(); got < 352 || got > 354 {
		t.Fatalf("main terminal did not settle after sidebar opened: %v", got)
	}
	tab1.panel.Set("hidden")
	tt.Advance(40 * time.Millisecond)
	if got := w.sideAnim.Peek(); got <= 0 || got >= 353 {
		t.Fatalf("sidebar did not animate closed: %v", got)
	}
	if got := w.sideSettledW.Peek(); got != 0 {
		t.Fatalf("main terminal did not release sidebar width on close: %v", got)
	}
	tt.Advance(300 * time.Millisecond)
	if got := w.sideAnim.Peek(); got > 1 {
		t.Fatalf("sidebar did not close: %v", got)
	}
}

func TestPanelPolicy(t *testing.T) {
	if shown("", 0, 0) || !shown("", 1, 0) || shown("hidden", 1, 0) || !shown("pin", 0, 0) || shown("", 1, 2) {
		t.Fatal("wrong sidebar policy")
	}
}
func TestOutput(t *testing.T) {
	var cr bool
	if got := string(normalizeLF([]byte("a\nb\r"), &cr)) + string(normalizeLF([]byte("\nc\n"), &cr)); got != "a\r\nb\r\nc\r\n" {
		t.Fatalf("%q", got)
	}
}
func TestPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one2shell", "settings.json")
	p := defaults()
	if err := persist(path, p); err != nil {
		t.Fatal(err)
	}
	p.Delay = 5
	if err := persist(path, p); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	var q preferences
	if err != nil || json.Unmarshal(b, &q) != nil || p != q {
		t.Fatal("save failed", err)
	}
}

func TestUpdateIconAndDialog(t *testing.T) {
	prev, old := cfg, smoke
	smoke = true
	cfg = ui.NewSignal(defaults())
	defer func() { cfg = prev; smoke = old }()
	w := newWorkspace()
	tab1 := &tab{title: ui.NewSignal("main"), panel: ui.NewSignal(""), jobs: ui.NewSignalFunc([]*job{}, slices.Equal[[]*job]), detail: ui.NewSignal[*job](nil)}
	w.tabs.Set([]*tab{tab1})
	w.current.Set(tab1)
	w.applyUpdate(updateSnapshot{phase: updateAvailable, version: "9.9.9", notes: "更新内容示例\n- 修复问题"})
	tt := ui.NewTester(w.view, 1100, 700)
	defer tt.Close()
	tt.Advance(250 * time.Millisecond)
	if _, ok := tt.Find("发现新版本 9.9.9"); !ok {
		t.Fatal("update icon missing in header", tt.Texts())
	}
	if err := tt.Click("发现新版本 9.9.9"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if !w.updDialog.Peek() || !tt.HasText("更新内容示例") || !tt.HasText("立即更新") {
		t.Fatal("update dialog did not show release notes", tt.Texts())
	}
	w.applyUpdate(updateSnapshot{phase: updateReady, version: "9.9.9"})
	tt.Advance(250 * time.Millisecond)
	if !tt.HasText("更新完成") || !tt.HasText("立即重启") {
		t.Fatal("restart prompt missing", tt.Texts())
	}
}
