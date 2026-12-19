//go:build !windows

package main

import (
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

func placeTerminalIME(uintptr, ui.Rect, *terminal.Terminal) {}
