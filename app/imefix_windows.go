package main

import (
	"math"
	"unsafe"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	win "golang.org/x/sys/windows"
)

var (
	imm32DLL                    = win.NewLazySystemDLL("imm32.dll")
	user32DLL                   = win.NewLazySystemDLL("user32.dll")
	procImmGetContext           = imm32DLL.NewProc("ImmGetContext")
	procImmReleaseContext       = imm32DLL.NewProc("ImmReleaseContext")
	procImmSetCompositionWindow = imm32DLL.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWindow   = imm32DLL.NewProc("ImmSetCandidateWindow")
	procImmGetOpenStatus        = imm32DLL.NewProc("ImmGetOpenStatus")
	procGetDpiForWindow         = user32DLL.NewProc("GetDpiForWindow")
)

type imePoint struct{ X, Y int32 }
type imeRect struct{ Left, Top, Right, Bottom int32 }
type imeCompositionForm struct {
	Style uint32
	Pos   imePoint
	Area  imeRect
}
type imeCandidateForm struct {
	Index uint32
	Style uint32
	Pos   imePoint
	Area  imeRect
}

const (
	imeCFSPoint   = 0x0002
	imeCFSExclude = 0x0080
)

// placeTerminalIME repositions the input method at a TUI's own drawn cursor
// when the TUI hides the terminal cursor and leaves it elsewhere. MyGo lays
// out the text input state before this hook runs, so this call corrects the
// composition and candidate windows for the frame just presented.
func placeTerminalIME(hwnd uintptr, bounds ui.Rect, term *terminal.Terminal) {
	if hwnd == 0 || term == nil || bounds.W <= 0 || bounds.H <= 0 {
		return
	}
	vp := term.Viewport()
	if vp.Rows <= 0 || vp.Cols <= 0 {
		return
	}
	rowH, top, ok := term.RowMetrics()
	if !ok || rowH <= 0 {
		return
	}
	col, row, found := fakeCursor(term.Snapshot(), vp.Rows)
	if !found || row < 0 || row >= vp.Rows {
		return
	}
	const padX = float32(23)
	cellW := (bounds.W - 2*padX) / float32(vp.Cols)
	if cellW <= 0 {
		return
	}
	x := bounds.X + padX + float32(col)*cellW
	y := bounds.Y + top + float32(row)*rowH
	scale := float32(1)
	if procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi != 0 {
			scale = float32(dpi) / 96
		}
	}
	at := imePoint{X: int32(math.Round(float64(x * scale))), Y: int32(math.Round(float64(y * scale)))}
	h := max(int32(1), int32(math.Round(float64(rowH*scale))))
	himc, _, _ := procImmGetContext.Call(hwnd)
	if himc == 0 {
		return
	}
	defer procImmReleaseContext.Call(hwnd, himc)
	if open, _, _ := procImmGetOpenStatus.Call(himc); open == 0 {
		return
	}
	comp := imeCompositionForm{Style: imeCFSPoint, Pos: at}
	procImmSetCompositionWindow.Call(himc, uintptr(unsafe.Pointer(&comp)))
	cand := imeCandidateForm{Style: imeCFSExclude, Pos: imePoint{X: at.X, Y: at.Y + h}, Area: imeRect{Left: at.X, Top: at.Y, Right: at.X + 1, Bottom: at.Y + h}}
	for i := uint32(0); i < 4; i++ {
		cand.Index = i
		procImmSetCandidateWindow.Call(himc, uintptr(unsafe.Pointer(&cand)))
	}
}
