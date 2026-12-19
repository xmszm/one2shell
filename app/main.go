package main

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

var windows = map[*workspace]bool{}
var cfg *ui.Signal[preferences]
var demo, smoke, quitting bool
var tray *mygo.Tray

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--demo":
			demo = true
		case "--smoke":
			demo, smoke = true, true
		case "--sample":
			sampleService()
			return
		case "-c", "run", "--gate":
			os.Exit(entry(os.Args[1:]))
		default:
			fmt.Fprintln(os.Stderr, "one2shell [--demo | run <program> <args...>]")
			os.Exit(2)
		}
	}
	mygo.App.SetName("one2shell")
	if err := ui.RegisterFont(monoData, "JetBrains Mono"); err != nil {
		log.Println(err)
	}
	cfg = ui.NewSignal(loadPreferences())
	if cfg.Peek().LowMemory && os.Getenv("MYGO_GPU") == "" {
		_ = os.Setenv("MYGO_GPU", "0")
	}
	setupUpdateAcceleration()
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })
	mygo.App.WhenReady(func() {
		if err := terminal.Load(); err != nil {
			go func() { mygo.Dialog.Error("one2shell", err.Error()); mygo.App.Quit() }()
			return
		}
		setupTray()
		openWindow()
		startUpdateLoop()
		go func() {
			time.Sleep(4 * time.Second)
			debug.FreeOSMemory()
		}()
	})
	mygo.App.OnWindowAllClosed(func() { mygo.App.Quit() })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func openWindow() { createWindow() }

func createWindow() *workspace {
	w := newWorkspace()
	opts := mygo.WindowOptions{Title: "one2shell", Width: 1280, Height: 800, MinWidth: 820, MinHeight: 560, TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 52, BackgroundColor: "#10121d", Content: ui.View(w.view)}
	if runtime.GOOS == "darwin" {
		opts.TitleBarStyle = mygo.TitleBarHiddenInset
	}
	opts.Hidden = smoke
	opts.DisableFocus = smoke
	w.win = mygo.NewWindow(opts)
	if smoke {
		w.win.ShowInactive()
	}
	windows[w] = true
	if runtime.GOOS == "windows" {
		_ = w.win.SetIcon(iconData)
	}
	w.win.OnClose(func(e *mygo.CloseEvent) {
		if w.closeToTray() {
			e.PreventDefault()
			w.win.Hide()
			return
		}
		if w.allowClose || !w.hasJobs() || !cfg.Peek().AskClose {
			return
		}
		e.PreventDefault()
		w.ask("关闭窗口并停止其中所有任务？", func() { w.allowClose = true; w.win.Close() })
	})
	w.win.OnClosed(func() {
		delete(windows, w)
		w.closed = true
		for _, t := range w.tabs.Peek() {
			t.close()
		}
	})
	w.addTab()
	if demo && len(windows) == 1 {
		w.samples()
	}
	if smoke && len(windows) == 1 {
		go w.capture()
	}
	return w
}

// Only used by the explicit --smoke startup check. Never send input to a user's shell.
func (w *workspace) capture() {
	for i, fn := range []func(){nil, w.settings, func() { w.page.Set("进程管理") }, func() {
		w.showSettings.Set(false)
		t := w.current.Peek()
		if len(t.jobs.Peek()) > 0 {
			t.detail.Set(t.jobs.Peek()[0])
		}
	}} {
		if fn != nil {
			w.win.Update(fn)
		}
		time.Sleep(1150 * time.Millisecond)
		b, err := w.win.CapturePage()
		if err != nil {
			log.Println(err)
			break
		}
		if err := os.WriteFile(fmt.Sprintf("native-%d.png", i), b, 0600); err != nil {
			log.Println(err)
			break
		}
	}
	w.win.Update(func() {
		t := w.current.Peek()
		if t == nil || len(t.jobs.Peek()) != 2 {
			log.Print("expected two demo services")
			w.allowClose = true
			w.win.Close()
			return
		}
		a, b := t.jobs.Peek()[0], t.jobs.Peek()[1]
		w.stop(t, a)
		w.ctx.After(1200*time.Millisecond, func() {
			if len(t.jobs.Peek()) == 1 && t.jobs.Peek()[0] == b && t.detail.Peek() == nil && b.state.Peek() == "running" {
				log.Print("smoke: stopped A; B still active; detail returned to list")
			} else {
				log.Print("smoke: task isolation failed")
			}
			w.allowClose = true
			w.win.Close()
		})
	})
}
