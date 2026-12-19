package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type preferences struct {
	Theme                                                                                                             int
	Accent, Background, Font, Shell, Directory                                                                        string
	Opacity, Blur, Size, Height, Cursor, Delay, Side                                                                  int
	Motion, Reduce, Icons, Ports, Duration, Wave, Confirm, AskClose, Blink, Copy, Notify, Accelerate, Tray, LowMemory bool
}

func defaults() preferences {
	return preferences{Accent: accents[0], Opacity: 77, Font: "JetBrains Mono", Size: 16, Height: 118, Shell: "系统默认", Delay: 2, Motion: true, Icons: true, Ports: true, Duration: true, Wave: true, AskClose: true, Blink: true, LowMemory: runtime.GOOS == "windows"}
}
func configFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "one2shell", "settings.json")
}
func (p *preferences) normalize() {
	p.Theme = max(0, min(2, p.Theme))
	p.Cursor = max(0, min(p.Cursor, 2))
	p.Side = max(0, min(p.Side, 2))
	p.Delay = max(0, min(30, p.Delay))
	p.Size = max(10, min(p.Size, 30))
	p.Height = max(100, min(p.Height, 180))
	p.Opacity = max(0, min(p.Opacity, 100))
	p.Blur = max(0, min(20, p.Blur))
	if _, err := s.ParseHex(p.Accent); err != nil {
		p.Accent = accents[0]
	}
	if !slices.Contains(shells(), p.Shell) {
		p.Shell = "系统默认"
	}
}
func loadPreferences() preferences {
	p := defaults()
	if smoke {
		return p
	}
	b, err := os.ReadFile(configFile())
	if err == nil && json.Unmarshal(b, &p) != nil {
		return defaults()
	}
	p.normalize()
	return p
}
func save(p preferences) {
	p.normalize()
	if p == cfg.Peek() {
		return
	}
	cfg.Set(p)
	if smoke {
		return
	}
	if err := persist(configFile(), p); err != nil {
		log.Print(err)
		go mygo.Dialog.Error("无法保存设置", err.Error())
	}
}
func persist(file string, p preferences) error {
	if file == "" {
		return fmt.Errorf("未找到配置目录")
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(p)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), file)
}
func shells() []string {
	if runtime.GOOS == "windows" {
		return []string{"系统默认", "powershell.exe", "pwsh.exe", "cmd.exe", filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", "bash.exe")}
	}
	return []string{"系统默认", "/bin/zsh", "/bin/bash", "/bin/sh"}
}

var sections = []struct{ title, icon string }{{"通用", "pane"}, {"外观", "appearance"}, {"字体与光标", "type"}, {"终端与 Shell", "term"}, {"进程管理", "pulse"}, {"快捷键", "keys"}, {"通知", "bell"}, {"关于", "info"}}

func (w *workspace) preferencesView() {
	ui.Row().Style(grow, s.Align(s.Stretch), s.Background(s.Palette.Background), enter(9)).Children(func() {
		ui.Column().Style(s.Width(232), s.Background(chromeColor), s.Padding(24, 14), s.Gap(6)).Children(func() {
			ui.SearchField(w.query).Placeholder("搜索设置").Label("搜索设置").Style(s.Height(36))
			ui.Box().Style(s.Height(15))
			for _, sec := range sections {
				if sec.title == "关于" {
					ui.Divider()
				}
				ui.ButtonBase().Label(sec.title).OnClick(func() { w.query.Set(""); w.page.Set(sec.title) }).Style(s.Height(42), s.Gap(13), s.Padding(0, 14), s.Justify(s.Start), s.Radius(8),
					s.Dynamic(func() s.Attr {
						if w.query.Get() == "" && w.page.Get() == sec.title {
							return s.Of(s.Background(s.Palette.Accent.Alpha(.13)), s.TextColor(s.Palette.Accent))
						}
						return s.Of(muted, s.Hover(s.Background(s.Palette.Surface)))
					})).Children(func() {
					ui.Icon(symbols[sec.icon]).Style(s.Width(18), s.Height(18))
					ui.Text(sec.title).Style(s.FontSize(15))
				})
			}
		})
		ui.Divider()
		ui.ScrollView().Style(grow, s.Align(s.Center), s.Padding(36, 35)).Children(func() {
			ui.DynamicOn(func() [2]string { return [2]string{w.page.Get(), strings.TrimSpace(w.query.Get())} }, func(key [2]string) {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(826), s.Gap(4), enter(12)).Children(func() {
					title := key[0]
					if key[1] != "" {
						title = "搜索设置"
					}
					ui.Row().Style(s.Height(54)).Children(func() {
						ui.Text(title).Style(s.FontSize(23), s.FontWeight(s.Bold))
						ui.Spacer()
						ui.ButtonBase().Label("恢复默认").Style(s.Padding(10), muted).OnClick(func() { w.ask("恢复所有默认设置？", func() { save(defaults()) }) }).Children(func() { ui.Text("恢复默认") })
					})
					w.fields(key[0], strings.ToLower(key[1]))
				})
			})
		})
	})
}

func groupTitle(name string) {
	ui.Text(name).Style(muted, s.FontWeight(s.Semibold), s.Padding(20, 0, 8, 0), s.FontSize(13))
}
func field(label string, child func()) {
	ui.Row().Style(s.MinHeight(49), s.Gap(12)).Children(func() { ui.Text(label).Style(grow, s.FontSize(15)); child() })
}
func bind[T comparable](read func(preferences) T, set func(*preferences, T)) *ui.Signal[T] {
	v := ui.NewSignal(read(cfg.Peek()))
	ui.Watch(func() T { return read(cfg.Get()) }, func(n, _ T) { v.Set(n) })
	ui.Watch(v.Get, func(n, _ T) {
		p := cfg.Peek()
		if n != read(p) {
			set(&p, n)
			save(p)
		}
	})
	return v
}
func (w *workspace) fields(page, query string) {
	count := 0
	section := ""
	matches := func(label string) bool {
		ok := section == page
		if query != "" {
			ok = strings.Contains(strings.ToLower(section+label), query)
		}
		if ok {
			count++
		}
		return ok
	}
	toggle := func(label string, key func(*preferences) *bool) {
		if !matches(label) {
			return
		}
		field(label, func() {
			v := bind(func(p preferences) bool { return *key(&p) }, func(p *preferences, v bool) { *key(p) = v })
			ui.Switch(v, "").Label(label)
		})
	}
	choice := func(label string, options []string, key func(*preferences) *int) {
		if !matches(label) {
			return
		}
		field(label, func() {
			v := bind(func(p preferences) string { return options[*key(&p)] }, func(p *preferences, v string) { *key(p) = slices.Index(options, v) })
			ui.Select(v, options).Label(label).Style(s.Width(202))
		})
	}
	pick := func(label string, options []string, key func(*preferences) *string) {
		if !matches(label) {
			return
		}
		field(label, func() {
			v := bind(func(p preferences) string { return *key(&p) }, func(p *preferences, v string) { *key(p) = v })
			ui.Select(v, options).Label(label).Style(s.Width(236))
		})
	}
	number := func(label, unit string, lo, hi int, key func(*preferences) *int) {
		if !matches(label) {
			return
		}
		field(label, func() {
			v := bind(func(p preferences) float64 { return float64(*key(&p)) }, func(p *preferences, v float64) { *key(p) = int(v + .5) })
			ui.Slider(v, float64(lo), float64(hi)).Label(label).Style(s.Width(205))
			ui.Text(func() string { return fmt.Sprintf("%.0f%s", v.Get(), unit) }).Style(s.Width(66), s.TextAlign(s.Center), s.Padding(6), s.Radius(6), s.Background(s.Palette.Surface))
		})
	}
	section = "通用"
	if matches("默认工作目录") {
		field("默认工作目录", func() {
			ui.Button(func() string {
				v := cfg.Get().Directory
				if v == "" {
					return "用户主目录"
				}
				return filepath.Base(v)
			}).OnClick(func() { w.chooseFile(true) })
			btn("close", "恢复用户主目录", func() { p := cfg.Peek(); p.Directory = ""; save(p) })
		})
	}
	toggle("选中即复制", func(p *preferences) *bool { return &p.Copy })
	toggle("下载加速（gh-proxy.com 镜像）", func(p *preferences) *bool { return &p.Accelerate })
	toggle("关闭窗口时最小化到托盘", func(p *preferences) *bool { return &p.Tray })
	toggle("低内存模式（CPU 渲染并关闭默认壁纸，重启生效）", func(p *preferences) *bool { return &p.LowMemory })
	section = "外观"
	if matches("主题") {
		w.themes()
	}
	if matches("强调色") {
		field("强调色", func() {
			for _, col := range accents {
				ui.ButtonBase().Label("强调色 "+col).Style(s.Width(22), s.Height(22), s.Radius(11), s.Background(s.Hex(col))).OnClick(func() { p := cfg.Peek(); p.Accent = col; save(p) }).Children(func() {
					ui.Show(func() bool { return cfg.Get().Accent == col }, func() { glyphIcon("check", 15, s.Hex("#191b26")) })
				})
			}
		})
	}
	if query == "" && page == section {
		ui.Divider()
		groupTitle("背景")
	}
	if matches("背景图片") {
		field("背景图片", func() {
			ui.Button(func() string {
				v := cfg.Get()
				if v.Background != "" {
					return filepath.Base(v.Background)
				}
				if v.Theme == 0 {
					return "dusk.jpg"
				}
				return "选择图片"
			}).OnClick(func() { w.chooseFile(false) })
			btn("close", "恢复主题背景", func() { p := cfg.Peek(); p.Background = ""; save(p) })
		})
	}
	number("图片不透明度", "%", 0, 100, func(p *preferences) *int { return &p.Opacity })
	number("背景模糊", " px", 0, 20, func(p *preferences) *int { return &p.Blur })
	toggle("界面动效", func(p *preferences) *bool { return &p.Motion })
	toggle("减少动态效果", func(p *preferences) *bool { return &p.Reduce })
	section = "字体与光标"
	pick("终端字体", []string{"JetBrains Mono", "monospace", "Consolas", "Menlo"}, func(p *preferences) *string { return &p.Font })
	number("字体大小", "", 10, 30, func(p *preferences) *int { return &p.Size })
	number("行高", "%", 100, 180, func(p *preferences) *int { return &p.Height })
	choice("光标形状（新标签页）", []string{"方块", "竖线", "下划线"}, func(p *preferences) *int { return &p.Cursor })
	toggle("光标闪烁（新标签页）", func(p *preferences) *bool { return &p.Blink })
	section = "终端与 Shell"
	pick("新标签页默认 Shell", shells(), func(p *preferences) *string { return &p.Shell })
	section = "进程管理"
	if query == "" && page == section {
		groupTitle("进程侧栏")
	}
	choice("显示方式", []string{"自动展开与收起", "固定显示", "手动展开"}, func(p *preferences) *int { return &p.Side })
	number("最短运行时间", " 秒", 0, 30, func(p *preferences) *int { return &p.Delay })
	if query == "" && page == section {
		ui.Divider()
		groupTitle("列表内容")
	}
	toggle("显示进程图标", func(p *preferences) *bool { return &p.Icons })
	toggle("显示监听端口", func(p *preferences) *bool { return &p.Ports })
	toggle("显示运行时长", func(p *preferences) *bool { return &p.Duration })
	toggle("显示输出活动波形", func(p *preferences) *bool { return &p.Wave })
	if query == "" && page == section {
		ui.Divider()
		groupTitle("停止与退出")
	}
	toggle("停止任务前确认", func(p *preferences) *bool { return &p.Confirm })
	toggle("关闭会话时有任务运行则询问", func(p *preferences) *bool { return &p.AskClose })
	section = "快捷键"
	for _, sc := range w.shortcuts() {
		if matches(sc.name) {
			field(sc.name, func() {
				m := "Ctrl+"
				if sc.mod == ui.Super {
					m = "⌘"
				} else if sc.mod&ui.Shift != 0 {
					m += "Shift+"
				}
				ui.Text(m + map[ui.Key]string{ui.KeyComma: ",", ui.KeyN: "N", ui.KeyT: "T", ui.KeyW: "W", ui.KeyJ: "J", ui.KeyTab: "Tab"}[sc.key]).Style(muted)
			})
		}
	}
	section = "通知"
	toggle("任务结束时发送系统通知", func(p *preferences) *bool { return &p.Notify })
	section = "关于"
	if matches("one2shell") {
		field("one2shell", func() {
			ui.Text(func() string {
				if v := mygo.App.Version(); v != "" {
					return "原生终端 · v" + v
				}
				return "原生终端"
			}).Style(muted)
		})
	}
	if count == 0 {
		ui.Text("未找到匹配的设置").Style(muted)
	}
}
func (w *workspace) chooseFile(dir bool) {
	go func() {
		opts := mygo.OpenDialogOptions{Directory: dir, Parent: w.win}
		if !dir {
			opts.Filters = []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg"}}}
		}
		paths, err := mygo.Dialog.Open(opts)
		if err != nil {
			w.fail(err)
			return
		}
		if len(paths) == 0 {
			return
		}
		w.win.Update(func() {
			p := cfg.Peek()
			if dir {
				p.Directory = paths[0]
			} else {
				p.Background = paths[0]
			}
			save(p)
		})
	}()
}
func (w *workspace) themes() {
	groupTitle("主题")
	ps := themePreviews()
	ui.Row().Style(s.Gap(15)).Children(func() {
		for i, n := range []string{"暮色", "石墨", "晴空"} {
			ui.ButtonBase().Label(n).Style(grow, s.Direction(s.Vertical), s.Gap(10), s.Align(s.Stretch)).OnClick(func() {
				p := cfg.Peek()
				p.Theme = i
				p.Background = ""
				p.Accent = []string{accents[0], accents[5], "#275ced"}[i]
				save(p)
			}).Children(func() {
				ui.Box().Style(s.AspectRatio(1.85), s.Padding(4), s.Radius(10), s.BorderWidth(1.5), s.BorderColor(func() s.Color {
					if cfg.Get().Theme == i {
						return s.Palette.Accent
					}
					return s.Palette.Border
				})).Children(func() {
					ui.Image(ps[i]).Fit(ui.Cover).Style(fill, s.Radius(6))
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Box().Style(s.Width(12), s.Height(12), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.TextMuted), s.Background(func() s.Color {
						if cfg.Get().Theme == i {
							return s.Palette.Accent
						}
						return s.Transparent
					}))
					ui.Text(n)
				})
			})
		}
	})
}

//go:embed brand/dusk-preview.png
var duskPreview []byte

//go:embed brand/carbon-preview.png
var carbonPreview []byte

//go:embed brand/day-preview.png
var dayPreview []byte

var (
	previewOnce sync.Once
	previewList []*ui.Bitmap
)

func themePreviews() []*ui.Bitmap {
	previewOnce.Do(func() {
		previewList = []*ui.Bitmap{
			scaledBitmap(duskPreview, 280, 175),
			scaledBitmap(carbonPreview, 280, 175),
			scaledBitmap(dayPreview, 280, 175),
		}
	})
	return previewList
}
