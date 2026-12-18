package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"golang.org/x/image/draw"
)

// trayIcon renders the app mark as a 32px black-on-transparent template image
// for the system tray; light areas (the eyes) stay transparent.
func trayIcon() []byte {
	src, err := png.Decode(bytes.NewReader(iconData))
	if err != nil {
		return nil
	}
	scaled := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	draw.CatmullRom.Scale(scaled, scaled.Bounds(), src, src.Bounds(), draw.Over, nil)
	out := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			r, g, b, a := scaled.At(x, y).RGBA()
			if a>>8 > 96 && (r+g+b)/3 < 0x80*257 {
				out.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil
	}
	return buf.Bytes()
}

func setupTray() {
	t, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "main",
		Icon:           trayIcon(),
		IconIsTemplate: true,
		ToolTip:        "one2shell",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "显示窗口", Click: func(*mygo.MenuItem, *mygo.Window) { showWindow(false) }},
			{Label: "新建窗口", Click: func(*mygo.MenuItem, *mygo.Window) { openWindow() }},
			{Label: "设置", Click: func(*mygo.MenuItem, *mygo.Window) { showWindow(true) }},
			{Label: "检查更新", Click: func(*mygo.MenuItem, *mygo.Window) { updater.CheckForUpdates() }},
			mygo.Separator(),
			{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { quitAll(nil) }},
		}),
	})
	if err != nil {
		log.Println("tray:", err)
		return
	}
	tray = t
}

func showWindow(settings bool) {
	var target *workspace
	for w := range windows {
		if w.closed {
			continue
		}
		if target == nil || w.win.IsVisible() && !target.win.IsVisible() {
			target = w
		}
	}
	if target == nil {
		target = createWindow()
	}
	if target.win.IsMinimized() {
		target.win.Restore()
	}
	target.win.Show()
	target.win.Focus()
	if settings {
		target.win.Update(target.settings)
	}
}
