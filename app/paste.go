package main

import (
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/transfer"
)

// quotePastedPath makes a local path safe to paste into the terminal's
// input as text. The AI tools then receive the path they would from a
// terminal that supports file-list clipboard pastes.
func quotePastedPath(path string) string {
	if path == "" {
		return ""
	}
	if strings.ContainsAny(path, " \t\n\r\"'`$&|;<>()[]{}*?!") {
		if runtimeIsWindows() {
			return `"` + path + `"`
		}
		return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	}
	return path
}

// pasteClipboardFiles handles a clipboard that holds files (Explorer
// "Copy", Finder, etc.). Such a clipboard has no text format, so the
// default paste path would send nothing or an empty bracketed paste.
func pasteClipboardFiles(term *terminal.Terminal, d transfer.Data) bool {
	files, err := d.Files()
	if err != nil || len(files) == 0 {
		return false
	}
	if text, err := d.Read(transfer.Text); err == nil && strings.TrimSpace(string(text)) != "" {
		return false
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		if quoted := quotePastedPath(file); quoted != "" {
			paths = append(paths, quoted)
		}
	}
	if len(paths) == 0 {
		return false
	}
	if term != nil {
		term.Paste(strings.Join(paths, " "))
	}
	return true
}
