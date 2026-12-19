package main

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type workspace struct {
	win                        *mygo.Window
	ctx                        *ui.Context
	tabs                       *ui.Signal[[]*tab]
	current                    *ui.Signal[*tab]
	hasSettings, showSettings  *ui.Signal[bool]
	page, query                *ui.Signal[string]
	clock                      *ui.Signal[int64]
	width                      *ui.Signal[float32]
	sideTarget                 *ui.Signal[float32]
	sideSettledW               *ui.Signal[float32]
	sideAnim                   *ui.Animated
	sidePref                   float32
	sideDragging               bool
	sideDragX, sideDragW       float32
	updPhase                   *ui.Signal[string]
	updVersion                 *ui.Signal[string]
	updNotes                   *ui.Signal[string]
	updProgress                *ui.Signal[float32]
	updErr                     *ui.Signal[string]
	updDialog                  *ui.Signal[bool]
	closed, allowClose, asking bool
}

func newWorkspace() *workspace {
	w := &workspace{tabs: ui.NewSignalFunc([]*tab{}, slices.Equal[[]*tab]), current: ui.NewSignal[*tab](nil), hasSettings: ui.NewSignal(false), showSettings: ui.NewSignal(false), page: ui.NewSignal("外观"), query: ui.NewSignal(""), clock: ui.NewSignal(time.Now().Unix()), width: ui.NewSignal[float32](353), sideTarget: ui.NewSignal[float32](0), sideSettledW: ui.NewSignal[float32](0), sidePref: 353}
	w.initUpdateSignals()
	return w
}
func (w *workspace) selectTab(t *tab) { w.current.Set(t); w.showSettings.Set(false) }
func (w *workspace) settings()        { w.hasSettings.Set(true); w.showSettings.Set(true) }
func (w *workspace) closeSettings()   { w.showSettings.Set(false); w.hasSettings.Set(false) }
func (w *workspace) remove(t *tab) {
	if t == nil || t.closed {
		return
	}
	tabs := slices.Clone(w.tabs.Peek())
	i := slices.Index(tabs, t)
	if i < 0 {
		return
	}
	if len(tabs) == 1 {
		w.win.Close()
		return
	}
	tabs = slices.Delete(tabs, i, i+1)
	if w.current.Peek() == t {
		w.current.Set(tabs[min(i, len(tabs)-1)])
	}
	w.tabs.Set(tabs)
	t.close()
}
func (w *workspace) closeTab(t *tab) {
	if t == nil {
		return
	}
	if len(t.all) > 0 && cfg.Peek().AskClose && len(w.tabs.Peek()) > 1 {
		w.ask("关闭会话并停止其中的任务？", func() { w.remove(t) })
	} else {
		w.remove(t)
	}
}
func (w *workspace) hasJobs() bool {
	for _, t := range w.tabs.Peek() {
		if len(t.all) > 0 {
			return true
		}
	}
	return false
}
func quitAll(parent *workspace) {
	for other := range windows {
		if other.hasJobs() && cfg.Peek().AskClose {
			if parent == nil || parent.closed {
				parent = other
			}
			parent.ask("退出并停止所有窗口中的任务？", func() {
				for a := range windows {
					a.allowClose = true
				}
				mygo.App.Quit()
			})
			return
		}
	}
	for a := range windows {
		a.allowClose = true
	}
	mygo.App.Quit()
}
func (w *workspace) quit() { quitAll(w) }
func (w *workspace) closeToTray() bool {
	return !w.allowClose && !quitting && cfg != nil && cfg.Peek().Tray
}
func (w *workspace) ask(title string, yes func()) {
	if w.asking {
		return
	}
	w.asking = true
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: w.win, Type: mygo.MessageWarning, Message: title, Buttons: []string{"取消", "确定"}, DestructiveButtons: []int{1}})
		w.win.Update(func() {
			w.asking = false
			if !w.closed && err == nil && res.Button == 1 {
				yes()
			}
		})
	}()
}
func (w *workspace) fail(err error) { go mygo.Dialog.Error("one2shell", err.Error()) }
func mygoNotify(name string, code int) {
	mygo.NewNotification(mygo.NotificationOptions{Title: name, Body: fmt.Sprintf("任务结束 · %d", code)}).Show()
}

func (w *workspace) key(mod ui.Modifiers, key ui.Key) bool {
	for _, sc := range w.shortcuts() {
		if sc.mod == mod && sc.key == key {
			sc.fn()
			return true
		}
	}
	return false
}

type shortcut struct {
	mod  ui.Modifiers
	key  ui.Key
	name string
	fn   func()
}

func primary() ui.Modifiers {
	if runtime.GOOS == "darwin" {
		return ui.Cmd
	}
	return ui.Ctrl | ui.Shift
}
func (w *workspace) shortcuts() []shortcut {
	m := primary()
	return []shortcut{
		{ui.Cmd, ui.KeyComma, "设置", w.settings},
		{m, ui.KeyN, "新建窗口", openWindow},
		{m, ui.KeyT, "新建标签页", w.addTab},
		{m, ui.KeyW, "关闭标签页", func() {
			if w.showSettings.Peek() {
				w.closeSettings()
			} else {
				w.closeTab(w.current.Peek())
			}
		}},
		{m, ui.KeyJ, "切换进程侧栏", w.toggle},
		{ui.Ctrl, ui.KeyTab, "下一个标签页", func() {
			tabs := w.tabs.Peek()
			if len(tabs) == 0 {
				return
			}
			idx := slices.Index(tabs, w.current.Peek()) + 1
			if w.showSettings.Peek() {
				idx = 0
			}
			if idx == len(tabs) && w.hasSettings.Peek() {
				w.settings()
				return
			}
			w.selectTab(tabs[idx%len(tabs)])
		}},
	}
}
func (w *workspace) appMenu(m *ui.Menu) {
	m.Item("新建窗口").Icon(menuIcons["new"]).Shortcut(primary(), ui.KeyN).OnClick(openWindow)
	m.Item("设置").Icon(menuIcons["gear"]).Shortcut(ui.Cmd, ui.KeyComma).OnClick(w.settings)
	m.Separator()
	m.Item("检查更新").OnClick(func() { checkForUpdates(true, w) })
	m.Separator()
	m.Item("退出").Icon(menuIcons["exit"]).OnClick(w.quit)
}
func (w *workspace) toggle() {
	if t := w.current.Peek(); t != nil {
		if shown(t.panel.Peek(), len(t.jobs.Peek()), cfg.Peek().Side) {
			t.panel.Set("hidden")
		} else {
			t.panel.Set("pin")
		}
	}
}

func shown(override string, n int, policy int) bool {
	if override != "" {
		return override == "pin"
	}
	return policy == 1 || (policy == 0 && n > 0)
}

func (w *workspace) sideVisible() bool {
	if w.showSettings.Peek() {
		return false
	}
	t := w.current.Peek()
	return t != nil && shown(t.panel.Peek(), len(t.jobs.Peek()), cfg.Peek().Side)
}
func (w *workspace) syncSideTarget() {
	if w.sideVisible() {
		w.sideTarget.Set(w.sidePref)
	} else {
		w.sideTarget.Set(0)
	}
}
func (w *workspace) sidePointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		w.sideDragging = true
		w.sideDragX = ev.Window.X
		w.sideDragW = w.sideAnim.Peek()
		w.sideAnim.Stop()
	case ui.PointerMove:
		if !w.sideDragging {
			return
		}
		next := min(max(w.sideDragW-(ev.Window.X-w.sideDragX), 240), 630)
		w.sidePref = next
		w.sideTarget.Set(next)
		w.sideAnim.Jump(next)
	case ui.PointerRelease, ui.PointerCancel:
		if w.sideDragging {
			w.sideDragging = false
			w.sideTarget.Set(w.sidePref)
			w.sideAnim.Set(w.sidePref)
			if !w.showSettings.Peek() {
				w.sideSettledW.Set(w.sidePref)
			}
		}
	}
}
func (w *workspace) view() {
	w.ctx = ui.Current()
	for _, sc := range w.shortcuts() {
		ui.Shortcut(sc.mod, sc.key, sc.fn)
	}
	w.sideAnim = ui.AnimateTo(func() float32 { return w.sideTarget.Get() }, ui.Animation{Duration: 190 * time.Millisecond, Ease: ui.EaseOut})
	ui.Watch(func() bool {
		if w.showSettings.Get() {
			return false
		}
		t := w.current.Get()
		return t != nil && shown(t.panel.Get(), len(t.jobs.Get()), cfg.Get().Side)
	}, func(on, _ bool) {
		if on {
			w.sideTarget.Set(w.sidePref)
		} else {
			w.sideTarget.Set(0)
			w.sideSettledW.Set(0)
		}
	})
	ui.Watch(func() float32 {
		if w.sideAnim.Settled() {
			return w.sideTarget.Get()
		}
		return -1
	}, func(v, _ float32) {
		if v < 0 || w.sideDragging || w.showSettings.Peek() {
			return
		}
		w.sideSettledW.Set(v)
	})
	ui.Watch(cfg.Get, func(p, old preferences) {
		w.ctx.SetTheme(p.uiTheme())
		for _, t := range w.tabs.Peek() {
			if t.shell == nil {
				continue
			}
			t.shell.UseTheme(p.termTheme())
			t.shell.SetFont(p.font())
			t.shell.SetCopyOnSelect(p.copyOnSelect())
			if p.Side != old.Side {
				t.panel.Set("")
			}
			for j := range t.all {
				j.apply(p)
			}
		}
	})
	w.ctx.After(350*time.Millisecond, w.tick)
	w.ctx.After(50*time.Millisecond, w.tickIME)
	ui.Box().Style(fill).Children(func() {
		w.backgroundLayer()
		ui.Column().Style(fill, s.TextColor(s.Palette.Text), s.FontSize(14)).Children(func() {
			w.header()
			ui.Show(w.showSettings, w.preferencesView, func() {
				ui.DynamicOn(w.current.Get, func(t *tab) {
					if t == nil {
						return
					}
					ui.Box().Style(grow, s.Overflow(s.Clip), enter(12)).Children(func() {
						term := func() {
							if t.shell != nil {
								el := terminal.View(t.shell).Style(fill)
								el.Focus()
								t.viewEl, t.hasView = el, true
							}
						}
						ui.Box().Style(fill, s.Overflow(s.Clip)).Children(func() {
							ui.Row().Style(fill, s.Align(s.Stretch)).Children(func() {
								ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(term)
								ui.Show(func() bool { return w.sideSettledW.Get() > 0.5 }, func() {
									ui.Box().Style(s.Width(func() float32 { return w.sideSettledW.Get() + 1 }), s.Height(s.Fill), s.NoShrink(true))
								})
							})
						})
					})
				})
			})
		})
		w.sidebarLayer()
		ui.Show(w.updDialog, w.updateModal)
	})
}
func (w *workspace) headerHeight() float32 {
	return max(w.ctx.TitleBar().Get().Height, 52) + 1
}

// backgroundLayer is the persistent bottom layer. It stays mounted while
// tabs and settings change, so the wallpaper is never rebuilt with content.
func (w *workspace) backgroundLayer() {
	ui.Box().Style(fill, s.Position(s.Absolute), s.Top(0), s.Left(0), s.ZIndex(0), s.Background(s.Palette.Background)).Children(func() {
		ui.DynamicOn(func() string {
			p := cfg.Get()
			return fmt.Sprint(p.Theme, ":", p.Background, ":", p.Blur, ":", p.LowMemory)
		}, func(string) {
			p := cfg.Peek()
			if p.Background != "" || (p.Theme == 0 && !p.LowMemory) {
				ui.Image(p.wallpaper()).Fit(ui.Cover).Style(fill, s.Position(s.Absolute), s.Top(0), s.Left(0), s.Opacity(func() float32 { return float32(cfg.Get().Opacity) / 100 }))
			}
		})
	})
}

// sidebarLayer is the content overlay above the main window and below
// modal dialogs. During its transition it covers the terminal; after the
// animation settles, the content layer reserves the same width once.
func (w *workspace) sidebarLayer() {
	ui.Show(func() bool { return w.sideAnim.Get() > 0.5 }, func() {
		ui.DynamicOn(w.current.Get, func(t *tab) {
			if t == nil {
				return
			}
			ui.Row().Style(s.Position(s.Absolute), s.Top(func() float32 { return w.headerHeight() }), s.Right(0), s.Height(func() float32 { return max(0, w.ctx.Size().Get().Height-w.headerHeight()) }), s.Width(func() float32 { return w.sideAnim.Get() + 1 }), s.Align(s.Stretch), s.ZIndex(10)).Children(func() {
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(s.Palette.Border), s.Cursor(s.CursorResizeColumn), s.Hover(s.Background(s.Palette.Accent))).OnPointer(w.sidePointer)
				ui.Box().Style(s.Width(func() float32 { return w.sideAnim.Get() }), s.Height(s.Fill), s.Overflow(s.Clip), s.NoShrink(true), s.Background(func() s.Color { return chromeColor() })).Children(func() { w.side(t) })
			})
		})
	})
}

func (w *workspace) tickIME() {
	if w.closed {
		return
	}
	if w.win != nil && w.win.IsFocused() && !w.showSettings.Peek() {
		if t := w.current.Peek(); t != nil && t.shell != nil && t.hasView {
			placeTerminalIME(w.win.NativeHandle(), t.viewEl.Bounds(), t.shell)
		}
	}
	w.ctx.After(50*time.Millisecond, w.tickIME)
}

func (w *workspace) header() {
	bar := w.ctx.TitleBar()
	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		return s.Of(s.Height(max(b.Height, 52)), s.Padding(0, b.Right+6, 0, b.Left+8), s.Gap(5), s.Align(s.Center), s.Background(chromeColor()))
	})).Children(func() {
		ui.ButtonBase().Label("应用菜单").Tooltip("应用菜单").Style(hit, s.Width(42), s.Height(38)).PopoverMenuButton(w.appMenu).Children(func() { ui.Image(logo).Style(s.Width(29), s.Height(29)) })
		w.updateButton()
		ui.Row().Style(s.Overflow(s.ScrollX), s.Gap(5), s.Shrink(1), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center)).Children(func() {
			ui.For(w.tabs, func(t *tab) *tab { return t }, func(t *tab) {
				w.tabButton(t.title, func() bool { return w.current.Get() == t && !w.showSettings.Get() }, func() { w.selectTab(t) }, func() { w.closeTab(t) }, "term")
			})
			ui.Show(w.hasSettings, func() { w.tabButton(ui.NewSignal("设置"), w.showSettings.Get, w.settings, w.closeSettings, "gear") })
		})
		btn("plus", "新建标签页", w.addTab)
		ui.Spacer()
		ui.Show(func() bool { return !w.showSettings.Get() }, func() { btn("pane", "切换进程侧栏", w.toggle) })
	})
	ui.Box().Style(s.Height(1), s.Background(s.Palette.Border))
}

func (w *workspace) tabButton(name *ui.Signal[string], active func() bool, choose, close func(), glyph string) {
	ui.Row().Style(s.MaxWidth(224), s.MinWidth(70), s.NoShrink(true), s.Height(36), s.Radius(8), s.Padding(0, 4, 0, 0), s.Dynamic(func() s.Attr {
		if active() {
			return s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
		}
		return s.Of(s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.Surface)))
	}), ui.Animate(&ui.Transition{Animation: ui.Snappy})).Children(func() {
		ui.ButtonBase().Style(s.MinWidth(0), s.Gap(9), s.Height(36), s.Padding(0, 10, 0, 13)).OnClick(choose).Children(func() {
			ui.Icon(symbols[glyph]).Style(s.Width(17), s.Height(17), s.TextColor(func() s.Color {
				if active() {
					return s.Palette.Accent
				}
				return s.Palette.TextMuted
			}))
			ui.Text(name).Style(s.SingleLine(true), s.FontSize(14), s.FontWeight(s.Medium))
		})
		ui.ButtonBase().Label("关闭 "+name.Peek()).Style(hit, s.Width(25), s.Height(25)).OnClick(close).Children(func() { glyphIcon("close", 14, s.Palette.TextMuted) })
	})
}

func (w *workspace) stop(t *tab, j *job) {
	stop := func() {
		if !t.all[j] || j.state.Peek() != "running" {
			return
		}
		j.state.Set("停止中")
		go func() {
			err := t.list.Stop(j.ref)
			w.win.Update(func() {
				if !t.closed && t.all[j] && err != nil {
					j.state.Set("未确认")
					w.fail(err)
				}
			})
		}()
	}
	if cfg.Peek().Confirm {
		w.ask("停止 "+j.label+"？", stop)
	} else {
		stop()
	}
}
func (w *workspace) stopButton(t *tab, j *job) {
	ui.DynamicOn(j.state.Get, func(state string) {
		if state == "running" {
			btn("stop", "停止 "+j.label, func() { w.stop(t, j) })
			return
		}
		ui.Text(state).Style(s.FontSize(12), s.TextColor(s.Palette.Warning))
		if state == "未确认" {
			btn("close", "移除记录", func() { w.forget(t, j) })
		}
	})
}

func (w *workspace) side(t *tab) {
	ui.Column().Style(fill, s.Background(func() s.Color { return chromeColor().Alpha(.28) }), enter(32)).Children(func() {
		ui.DynamicOn(t.detail.Get, func(j *job) {
			if j != nil {
				ui.Column().Style(fill, enter(30)).Children(func() {
					ui.Row().Style(s.Padding(8, 13), s.Gap(8)).Children(func() {
						btn("back", "返回进程", func() { t.detail.Set(nil) })
						ui.Text(j.label).Style(grow, s.Font("JetBrains Mono"), s.SingleLine(true))
						w.stopButton(t, j)
					})
					ui.Divider()
					terminal.View(j.log).Style(grow)
				})
				return
			}
			ui.Row().Style(s.Padding(16, 13, 10, 20), s.Gap(10)).Children(func() {
				glyphIcon("pulse", 19, s.Palette.Accent)
				ui.Text("进程").Style(s.FontWeight(s.Semibold), s.FontSize(16))
				ui.Text(func() string { return fmt.Sprint(len(t.jobs.Get())) }).Style(s.Padding(2, 6), s.Radius(6), s.Background(s.Palette.SurfaceHover), muted, s.FontSize(12))
				ui.Spacer()
				ui.ButtonBase().Label("固定侧栏").Tooltip("固定侧栏").Style(hit).OnClick(func() {
					if t.panel.Peek() == "pin" {
						t.panel.Set("")
					} else {
						t.panel.Set("pin")
					}
				}).Children(func() {
					ui.Icon(symbols["pin"]).Style(s.Width(17), s.Height(17), s.TextColor(func() s.Color {
						if t.panel.Get() == "pin" {
							return s.Palette.Accent
						}
						return s.Palette.TextMuted
					}))
				})
				btn("close", "收起侧栏", func() { t.panel.Set("hidden") })
			})
			ui.ScrollView().Style(grow, s.Padding(4, 12), s.Gap(6)).Children(func() {
				ui.For(t.jobs, func(j *job) *job { return j }, func(j *job) { w.jobRow(t, j) })
			})
		})
	})
}
func (w *workspace) jobRow(t *tab, j *job) {
	ui.Row().Style(s.Height(71), s.Padding(0, 8, 0, 12), s.Radius(9), s.Hover(s.Background(s.Palette.SurfaceHover)), enter(12)).Children(func() {
		ui.ButtonBase().Label("查看 "+j.label).OnClick(func() { t.detail.Set(j) }).Style(grow, s.Height(s.Fill), s.Gap(12), s.Justify(s.Start)).Children(func() {
			ui.Show(func() bool { return cfg.Get().Icons }, func() {
				kind := "term"
				label := strings.ToLower(j.label)
				switch {
				case strings.Contains(label, "web") || strings.Contains(label, "dev"):
					kind = "window"
				case strings.Contains(label, "api") || strings.Contains(label, "python"):
					kind = "server"
				case strings.Contains(label, "test"):
					kind = "test"
				}
				ui.Box().Children(func() {
					glyphIcon(kind, 21, s.Palette.Accent)
					ui.Box().Style(s.Position(s.Absolute), s.Right(-2), s.Bottom(-1), s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Palette.Success))
				})
			})
			ui.Column().Style(grow, s.Gap(5)).Children(func() {
				ui.Text(j.label).Style(s.SingleLine(true), s.Font("JetBrains Mono"), s.FontSize(14.5))
				ui.Row().Style(s.Gap(11)).Children(func() {
					ui.Show(func() bool { return cfg.Get().Ports && j.port.Get() > 0 }, func() {
						ui.Text(func() string { return fmt.Sprintf(":%d ↗", j.port.Get()) }).Style(s.FontSize(13), s.TextColor(s.Palette.Accent), s.Cursor(s.CursorPointer)).OnClick(func() { _ = mygo.Shell.OpenExternal(fmt.Sprintf("http://127.0.0.1:%d/", j.port.Peek())) })
					})
					ui.Show(func() bool { return cfg.Get().Duration }, func() {
						ui.Text(func() string { return (time.Duration(max(0, w.clock.Get()-j.started.Unix())) * time.Second).String() }).Style(s.Font("JetBrains Mono"), muted, s.FontSize(12))
					})
					ui.Spacer()
					ui.Show(func() bool { return cfg.Get().Wave }, func() {
						ui.Row().Style(s.Gap(2), s.Height(18)).Children(func() {
							for i := range 14 {
								ui.Box().Style(s.Width(1.7), s.Height(func() float32 { return 2 + float32(j.samples.Get()[i]) }), s.Radius(1), s.Background(s.Palette.Accent))
							}
						})
					})
				})
			})
		})
		w.stopButton(t, j)
	})
}
