package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

//go:embed brand/dusk.jpg
var wallpaperData []byte

//go:embed brand/JetBrainsMono-Regular.ttf
var monoData []byte

//go:embed resources/icon.png
var iconData []byte

var (
	logo      = scaledBitmap(iconData, 128, 128)
	fill      = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	grow      = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	muted     = s.TextColor(s.Palette.TextMuted)
	hit       = s.Of(s.Width(34), s.Height(34), s.NoShrink(true), s.Cursor(s.CursorPointer), s.Radius(7), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
	symbols   = map[string]*ui.SVG{}
	menuIcons = map[string]*mygo.MenuIcon{}
	accents   = []string{"#ff9d79", "#f08cab", "#c6a5ff", "#88afff", "#84d7bd", "#c3ef88"}
)

func init() {
	for name, paths := range map[string]string{
		"term":       `<rect x="2" y="4" width="20" height="16" rx="3"/><path d="m6 9 3 3-3 3m6 0h5"/>`,
		"plus":       `<path d="M4 12h16M12 4v16"/>`,
		"close":      `<path d="m5 5 14 14M5 19 19 5"/>`,
		"pane":       `<rect x="2" y="4" width="20" height="16" rx="3"/><path d="M15 4v16"/>`,
		"back":       `<path d="m15 5-7 7 7 7"/>`,
		"pin":        `<path d="M6 3h12M8 3v9l-3 3h14l-3-3V3m-4 12v6"/>`,
		"pulse":      `<path d="M1 12h5l4-8 5 16 3-8h5"/>`,
		"window":     `<rect x="2" y="3" width="20" height="18" rx="3"/><path d="M2 9h20m-12 3-3 3 3 3m4-6 3 3-3 3"/>`,
		"server":     `<rect x="2" y="3" width="20" height="7" rx="2"/><rect x="2" y="14" width="20" height="7" rx="2"/><path d="M6 6.5h3M6 17.5h3"/>`,
		"test":       `<path d="M7 3h10M9 3v7l-6 9q-1 2 2 2h14q3 0 2-2l-6-9V3M6 15h12"/>`,
		"stop":       `<circle cx="12" cy="12" r="10"/><rect x="9" y="9" width="6" height="6" rx="1" fill="white"/>`,
		"new":        `<rect x="2" y="3" width="20" height="15" rx="2"/><path d="M8 21h8m-4-3v3m-3-11h6m-3-3v6"/>`,
		"gear":       `<path d="m10 2-.6 2.1-2.2 1.2L5 4.8 2.8 8.5l1.6 1.7v3.6l-1.6 1.7L5 19.2l2.2-.5 2.2 1.2L10 22h4l.6-2.1 2.2-1.2 2.2.5 2.2-3.7-1.6-1.7v-3.6l1.6-1.7L19 4.8l-2.2.5-2.2-1.2L14 2Z"/><circle cx="12" cy="12" r="3.2"/>`,
		"exit":       `<path d="M11 3H4v18h7M8 12h13m-5-5 5 5-5 5"/>`,
		"appearance": `<circle cx="12" cy="12" r="9"/><path d="M12 3v18M5 8h7m-9 4h9m-7 4h7"/>`,
		"type":       `<path d="M3 7V4h13v3M9.5 4v16M5 20h9m-1-9h9m-4.5 0v9"/>`,
		"keys":       `<rect x="2" y="5" width="20" height="14" rx="3"/><path d="M6 9h1m4 0h2m4 0h1M6 12h1m4 0h2m4 0h1M8 15h8"/>`,
		"bell":       `<path d="M5 9a7 7 0 0 1 14 0v4l2 4H3l2-4ZM10 21h4"/>`,
		"info":       `<circle cx="12" cy="12" r="9"/><path d="M12 11v6m0-10v.5"/>`,
		"check":      `<path d="m5 12 4 4 10-10"/>`,
		"folder":     `<path d="M2 5h8l3 3h9v12H2Z"/>`,
		"update":     `<path d="M12 3v12m0 0 4-4m-4 4-4-4"/><path d="M4 16v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/>`,
		"restart":    `<path d="M20 12a8 8 0 1 1-2.3-5.7"/><path d="M20 4v5h-5"/>`,
	} {
		svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="white" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">` + paths + "</svg>"))
		symbols[name] = svg
		if name == "new" || name == "gear" || name == "exit" {
			menuIcons[name], _ = mygo.NewMenuIconSVG(svg, true)
		}
	}
}
func glyphIcon(name string, n float32, c s.Color) {
	ui.Icon(symbols[name]).Style(s.Width(n), s.Height(n), s.TextColor(c))
}
func btn(ic, label string, fn func()) {
	ui.ButtonBase().KeepFocus().Label(label).Tooltip(label).Style(hit).OnClick(fn).Children(func() { glyphIcon(ic, 18, s.Palette.TextMuted) })
}
func hoverAnim() s.Attr { return ui.Animate(&ui.Transition{Animation: ui.Snappy}) }
func enter(px float32) s.Attr {
	if !cfg.Peek().Motion || cfg.Peek().Reduce {
		return s.Of(s.Opacity(1))
	}
	return s.Of(s.Enter(s.X(px), s.Opacity(.05)), s.Exit(s.X(px), s.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true, Pose: true, Colors: true, Position: true, ExitDuration: 130 * time.Millisecond}))
}
func chromeColor() s.Color {
	switch cfg.Get().Theme {
	case 1:
		return s.Hex("#191c1c")
	case 2:
		return s.Hex("#e7effc")
	}
	return s.Hex("#131522")
}
func (p preferences) uiTheme() *ui.Theme {
	t := ui.DarkTheme()
	if p.Theme == 2 {
		t = ui.LightTheme()
	}
	t = t.WithAccent(s.Hex(p.Accent))
	t.InactiveAccent = t.Accent.Alpha(.86)
	if p.Theme == 0 {
		t.Background = s.Hex("#0d0f1b")
		t.Surface = s.Hex("#202331")
		t.SurfaceHover = s.Hex("#2b2e40")
		t.Text = s.Hex("#e9ebf7")
		t.TextMuted = s.Hex("#b4b9cf")
		t.Border = s.Hex("#2c3041")
	}
	if p.Theme == 1 {
		t.Background = s.Hex("#111414")
		t.Surface = s.Hex("#202423")
		t.SurfaceHover = s.Hex("#2b312f")
	}
	return t
}
func (p preferences) termTheme() *terminal.Theme {
	t := terminal.DarkTheme()
	if p.Theme == 2 {
		t = terminal.LightTheme()
	}
	u := p.uiTheme()
	t.Foreground = u.Text
	t.Background = u.Background
	t.Cursor = u.Accent
	if p.Theme == 0 {
		for i, c := range []string{"#252734", "#ff8890", "#85dbbe", "#ffc596", "#abc3ff", "#d0afff", "#7de2ea", "#e0e3ed"} {
			t.Palette[i] = s.Hex(c)
		}
	}
	return t
}
func (p preferences) font() terminal.Font {
	return terminal.Font{Family: p.Font, Size: float32(p.Size), LineHeight: float32(p.Height) / 100}
}
func (p preferences) copyOnSelect() terminal.CopyOnSelect {
	if p.Copy {
		return terminal.CopyOnSelectClipboard
	}
	return 0
}

// scaledBitmap decodes an embedded image down to the size the UI shows,
// keeping the bitmap small instead of holding full-resolution pixels.
func scaledBitmap(data []byte, maxW, maxH int) *ui.Bitmap {
	info, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	w, h := info.Width, info.Height
	if w > maxW || h > maxH {
		f := min(float64(maxW)/float64(w), float64(maxH)/float64(h))
		w, h = max(1, int(float64(w)*f+0.5)), max(1, int(float64(h)*f+0.5))
	}
	if w == info.Width && h == info.Height {
		return ui.NewBitmap(src)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return ui.NewBitmap(dst)
}

var (
	skyOnce sync.Once
	skyBmp  *ui.Bitmap
)

func defaultWallpaper() *ui.Bitmap {
	skyOnce.Do(func() { skyBmp = scaledBitmap(wallpaperData, 1024, 640) })
	return skyBmp
}

var cache struct {
	key string
	b   *ui.Bitmap
}

func (p preferences) wallpaper() *ui.Bitmap {
	if p.Background == "" && p.Blur == 0 {
		return defaultWallpaper()
	}
	key := fmt.Sprintf("%d:%s", p.Blur, p.Background)
	if key == cache.key {
		return cache.b
	}
	data := wallpaperData
	if p.Background != "" {
		if st, err := os.Stat(p.Background); err == nil && st.Size() < 24<<20 {
			if b, e := os.ReadFile(p.Background); e == nil {
				data = b
			}
		}
	}
	info, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || int64(info.Width)*int64(info.Height) > 16_000_000 {
		return defaultWallpaper()
	}
	src, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return defaultWallpaper()
	}
	// 缩小再由 GPU 线性采样，仅缓存最后一张。
	step := max(1, p.Blur)
	dw, dh := max(1, info.Width/step), max(1, info.Height/step)
	const maxSide = 1600
	if f := min(1, min(float64(maxSide)/float64(dw), float64(maxSide)/float64(dh))); f < 1 {
		dw, dh = max(1, int(float64(dw)*f+0.5)), max(1, int(float64(dh)*f+0.5))
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	cache.key, cache.b = key, ui.NewBitmap(dst)
	return cache.b
}
