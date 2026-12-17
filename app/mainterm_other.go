//go:build !windows

package main

import "github.com/egoist/mygo/plugins/terminal"

func newMainTerminal(opts terminal.Options) (*terminal.Terminal, error) {
	return terminal.New(opts)
}
