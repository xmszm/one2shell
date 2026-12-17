package main

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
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
