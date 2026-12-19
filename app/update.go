package main

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Update phases. The header shows an update button while a new version is
// known, downloading, or installed and waiting for a restart.
const (
	updateIdle        = ""
	updateChecking    = "checking"
	updateAvailable   = "available"
	updateDownloading = "downloading"
	updateReady       = "ready"
	updateError       = "error"
)

type updateSnapshot struct {
	phase    string
	version  string
	notes    string
	progress float32
	err      string
}

type updateState struct {
	phase    string
	version  string
	notes    string
	progress float32
	err      string
	update   *mygo.Update
	busy     bool
}

var updates updateState

var lastProgressPost atomic.Int64

func updateSnapshotNow() updateSnapshot {
	return updateSnapshot{phase: updates.phase, version: updates.version, notes: updates.notes, progress: updates.progress, err: updates.err}
}

func notifyUpdates() {
	snap := updateSnapshotNow()
	for w := range windows {
		if w == nil || w.closed || w.win == nil {
			continue
		}
		w.win.Update(func() { w.applyUpdate(snap) })
	}
}

func setUpdatePhase(phase string, err error) {
	updates.phase = phase
	if err != nil {
		updates.err = err.Error()
	} else if phase != updateError {
		updates.err = ""
	}
	if phase == updateReady {
		updates.progress = 1
	}
	notifyUpdates()
}

func startUpdateInstall() {
	if updates.update == nil || updates.busy {
		return
	}
	updates.busy = true
	updates.progress = 0
	updates.err = ""
	updates.phase = updateDownloading
	notifyUpdates()
	up := updates.update
	go func() {
		err := up.Install(context.Background(), func(downloaded, total int64) {
			if total <= 0 {
				return
			}
			pct := float32(downloaded) / float32(total)
			if pct < 0 {
				pct = 0
			}
			if pct > 1 {
				pct = 1
			}
			now := time.Now().UnixMilli()
			prev := lastProgressPost.Load()
			if now-prev < 80 && pct < 1 {
				return
			}
			lastProgressPost.Store(now)
			mygo.RunOnMain(func() {
				updates.progress = pct
				notifyUpdates()
			})
		})
		mygo.RunOnMain(func() {
			updates.busy = false
			if err != nil {
				setUpdatePhase(updateError, err)
				return
			}
			setUpdatePhase(updateReady, nil)
		})
	}()
}

// checkForUpdates checks the release feed in the background. manual shows a
// message when the app is up to date or the check fails, and opens the
// update dialog when something new is found.
func checkForUpdates(manual bool, parent *workspace) {
	if updates.phase == updateReady {
		if manual && parent != nil {
			parent.win.Update(func() { parent.updDialog.Set(true) })
		}
		return
	}
	if updates.busy {
		if manual && parent != nil {
			parent.win.Update(func() { parent.updDialog.Set(true) })
		}
		return
	}
	if updates.phase == updateChecking {
		if manual && parent != nil {
			parent.win.Update(func() { parent.updDialog.Set(true) })
		}
		return
	}
	if updates.phase == updateAvailable {
		if manual && parent != nil {
			parent.win.Update(func() { parent.updDialog.Set(true) })
		}
		return
	}
	if !mygo.Updater.Enabled() {
		if manual && parent != nil {
			parent.notice("当前版本不支持自动更新", "请从发布页面下载新版本。")
		}
		return
	}
	updates.busy = true
	updates.phase = updateChecking
	updates.err = ""
	if manual && parent != nil {
		parent.win.Update(func() { parent.applyUpdate(updateSnapshotNow()) })
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		up, err := mygo.Updater.Check(ctx)
		mygo.RunOnMain(func() {
			updates.busy = false
			if err != nil {
				if errors.Is(err, mygo.ErrUpdatesDisabled) {
					updates.phase = updateIdle
					notifyUpdates()
					if manual && parent != nil {
						parent.notice("当前版本不支持自动更新", "请从发布页面下载新版本。")
					}
					return
				}
				updates.phase = updateError
				updates.err = err.Error()
				notifyUpdates()
				if manual && parent != nil {
					parent.openUpdateDialog()
				}
				return
			}
			if up == nil {
				updates.phase = updateIdle
				notifyUpdates()
				if manual && parent != nil {
					parent.notice("one2shell 已是最新版本", "当前版本 "+mygo.App.Version()+" 暂无可用更新。")
				}
				return
			}
			updates.update = up
			updates.version = up.Version
			updates.notes = up.Notes
			updates.progress = 0
			updates.phase = updateAvailable
			notifyUpdates()
			if parent != nil {
				parent.win.Update(func() { parent.updDialog.Set(true) })
			}
		})
	}()
}

func startUpdateLoop() {
	go func() {
		timer := time.NewTimer(8 * time.Second)
		defer timer.Stop()
		<-timer.C
		checkForUpdates(false, nil)
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			if updates.phase != updateReady && updates.phase != updateAvailable && !updates.busy {
				checkForUpdates(false, nil)
			}
		}
	}()
}

func (w *workspace) notice(title, detail string) {
	go func() {
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{Parent: w.win, Type: mygo.MessageInfo, Message: title, Detail: detail, Buttons: []string{"知道了"}})
	}()
}

func (w *workspace) initUpdateSignals() {
	snap := updateSnapshotNow()
	w.updPhase = ui.NewSignal(snap.phase)
	w.updVersion = ui.NewSignal(snap.version)
	w.updNotes = ui.NewSignal(snap.notes)
	w.updProgress = ui.NewSignal(snap.progress)
	w.updErr = ui.NewSignal(snap.err)
	w.updDialog = ui.NewSignal(false)
}

func (w *workspace) applyUpdate(s updateSnapshot) {
	w.updPhase.Set(s.phase)
	w.updVersion.Set(s.version)
	w.updNotes.Set(s.notes)
	w.updProgress.Set(s.progress)
	w.updErr.Set(s.err)
	if s.phase == updateReady && w.win != nil && w.win.IsVisible() {
		w.updDialog.Set(true)
	}
}

func (w *workspace) openUpdateDialog() {
	if w.win == nil {
		w.updDialog.Set(true)
		return
	}
	w.win.Update(func() { w.updDialog.Set(true) })
}

func (w *workspace) updateButton() {
	ui.Show(func() bool {
		p := w.updPhase.Get()
		return p == updateAvailable || p == updateDownloading || p == updateReady || p == updateError
	}, func() {
		ui.DynamicOn(w.updPhase.Get, func(phase string) {
			switch phase {
			case updateReady:
				ui.ButtonBase().Label("重启以完成更新").Tooltip("更新已完成，点击重启").Style(s.Height(30), s.Padding(0, 11), s.Gap(6), s.Radius(8), s.Background(s.Palette.Accent), s.TextColor(s.Hex("#131522")), s.Cursor(s.CursorPointer), s.Hover(s.Opacity(.9))).OnClick(func() { w.openUpdateDialog() }).Children(func() {
					glyphIcon("restart", 15, s.Hex("#131522"))
					ui.Text("重启").Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#131522")))
				})
			case updateDownloading:
				ui.ButtonBase().Label("正在下载更新").Tooltip("正在下载更新").Style(hit, s.Width(38), s.Height(34)).OnClick(func() { w.openUpdateDialog() }).Children(func() {
					glyphIcon("update", 18, s.Palette.Accent)
				})
			case updateError:
				ui.ButtonBase().Label("更新失败，点击重试").Tooltip("更新失败，点击重试").Style(hit, s.Width(38), s.Height(34)).OnClick(func() { w.openUpdateDialog() }).Children(func() {
					glyphIcon("update", 18, s.Palette.Warning)
				})
			default:
				ui.ButtonBase().Label("发现新版本 "+w.updVersion.Peek()).Tooltip("发现新版本 "+w.updVersion.Peek()+"，点击查看更新内容").Style(hit, s.Width(38), s.Height(34), s.Position(s.Relative)).OnClick(func() { w.openUpdateDialog() }).Children(func() {
					glyphIcon("update", 18, s.Palette.Accent)
					ui.Box().Style(s.Position(s.Absolute), s.Top(7), s.Right(7), s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Palette.Accent))
				})
			}
		})
	})
}

func (w *workspace) updateModal() {
	ui.Box().Style(fill, s.Position(s.Absolute), s.Top(0), s.Left(0), s.ZIndex(100), s.Background(s.Hex("#05060d").Alpha(.64)), s.Align(s.Center), s.Justify(s.Center), enter(8)).Children(func() {
		ui.Column().Style(s.Width(620), s.MaxWidth(s.Percent(90)), s.Height(450), s.MaxHeight(s.Percent(85)), s.Background(s.Palette.Surface), s.Radius(14), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(24, 24, 18, 22), s.Gap(13)).Children(func() {
			ui.DynamicOn(func() string { return w.updPhase.Get() }, func(phase string) {
				switch phase {
				case updateAvailable:
					ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
						glyphIcon("update", 22, s.Palette.Accent)
						ui.Column().Style(grow, s.Gap(3)).Children(func() {
							ui.Text("发现新版本 one2shell "+w.updVersion.Peek()).Style(s.FontSize(17), s.FontWeight(s.Semibold))
							ui.Text("当前版本 "+mygo.App.Version()+" · 更新内容").Style(s.FontSize(12), muted)
						})
					})
					ui.Divider()
					ui.ScrollView().Style(grow, s.Padding(0, 4)).Children(func() {
						ui.Text(func() string {
							if notes := w.updNotes.Get(); notes != "" {
								return notes
							}
							return "暂无更新说明。"
						}).Style(s.FontSize(13), s.Width(s.Fill), s.TextColor(s.Palette.Text))
					})
					ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
						ui.Button("稍后提醒").Style(s.Height(38), s.Padding(0, 18), s.Radius(9), hoverAnim()).OnClick(func() { w.updDialog.Set(false) })
						ui.PrimaryButton("立即更新").Style(s.Height(38), s.Padding(0, 22), s.Radius(9), s.Background(s.Palette.Accent), s.TextColor(s.Hex("#131522")), hoverAnim()).OnClick(func() { startUpdateInstall() })
					})
				case updateDownloading:
					ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
						glyphIcon("update", 22, s.Palette.Accent)
						ui.Column().Style(grow, s.Gap(3)).Children(func() {
							ui.Text("正在下载 one2shell "+w.updVersion.Peek()).Style(s.FontSize(17), s.FontWeight(s.Semibold))
							ui.Text("下载完成后会提示重启应用").Style(s.FontSize(12), muted)
						})
					})
					ui.Box().Style(grow, s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
						ui.ProgressBar(func() float64 { return float64(w.updProgress.Get()) }).Style(s.Width(s.Fill), s.Height(8), s.Radius(4), s.Background(s.Palette.SurfaceHover))
						ui.Text(func() string { return fmt.Sprintf("%d%%", int(w.updProgress.Get()*100+0.5)) }).Style(s.FontSize(13), muted)
					})
					ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
						ui.Button("后台下载").Style(s.Height(38), s.Padding(0, 18), s.Radius(9), hoverAnim()).OnClick(func() { w.updDialog.Set(false) })
					})
				case updateReady:
					ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Box().Style(s.Width(42), s.Height(42), s.Radius(21), s.Background(s.Palette.Accent.Alpha(.16)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							glyphIcon("check", 22, s.Palette.Accent)
						})
						ui.Column().Style(grow, s.Gap(4)).Children(func() {
							ui.Text("更新完成").Style(s.FontSize(18), s.FontWeight(s.Semibold))
							ui.Text("one2shell "+w.updVersion.Peek()+" 已安装，是否立即重启应用？").Style(s.FontSize(13), muted)
						})
					})
					ui.Spacer()
					ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
						ui.Button("稍后重启").Style(s.Height(38), s.Padding(0, 18), s.Radius(9), hoverAnim()).OnClick(func() { w.updDialog.Set(false) })
						ui.PrimaryButton("立即重启").Style(s.Height(38), s.Padding(0, 22), s.Radius(9), s.Background(s.Palette.Accent), s.TextColor(s.Hex("#131522")), hoverAnim()).OnClick(func() { mygo.App.Relaunch() })
					})
				case updateError:
					ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
						glyphIcon("info", 22, s.Palette.Warning)
						ui.Text("更新未完成").Style(s.FontSize(18), s.FontWeight(s.Semibold))
					})
					ui.Text(func() string { return w.updErr.Get() }).Style(s.FontSize(12.5), s.TextColor(s.Palette.Warning), s.BreakAll(true), s.Width(s.Fill))
					ui.Spacer()
					ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
						ui.Button("关闭").Style(s.Height(38), s.Padding(0, 18), s.Radius(9), hoverAnim()).OnClick(func() { w.updDialog.Set(false) })
						ui.PrimaryButton("重试下载").Style(s.Height(38), s.Padding(0, 22), s.Radius(9), s.Background(s.Palette.Accent), s.TextColor(s.Hex("#131522")), hoverAnim()).OnClick(func() {
							updates.phase = updateAvailable
							updates.err = ""
							notifyUpdates()
							startUpdateInstall()
						})
					})
				case updateChecking:
					ui.Column().Style(grow, s.Gap(14), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.ProgressBar(-1.0).Style(s.Width(260), s.Height(7), s.Radius(4))
						ui.Text("正在检查更新…").Style(s.FontSize(14), muted)
					})
				default:
					ui.Column().Style(grow, s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("one2shell 已是最新版本").Style(s.FontSize(17), s.FontWeight(s.Semibold))
						ui.Text("当前版本 "+mygo.App.Version()).Style(s.FontSize(13), muted)
					})
					ui.Row().Style(s.Justify(s.End)).Children(func() {
						ui.Button("关闭").Style(s.Height(38), s.Padding(0, 18), s.Radius(9), hoverAnim()).OnClick(func() { w.updDialog.Set(false) })
					})
				}
			})
		})
	})
}
