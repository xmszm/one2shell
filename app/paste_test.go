package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
)

func TestQuotePastedPath(t *testing.T) {
	for _, path := range []string{`C:\work\demo.txt`, `C:\work with space\demo.txt`, `/tmp/work/demo.txt`, `/tmp/work with space/demo.txt`} {
		got := quotePastedPath(path)
		if got == "" || !strings.Contains(got, "demo.txt") {
			t.Fatalf("quotePastedPath(%q) = %q", path, got)
		}
		if strings.Contains(path, " ") && !strings.ContainsAny(got, "\"'") {
			t.Fatalf("path with spaces was not quoted: %q -> %q", path, got)
		}
	}
}

func TestPasteClipboardFiles(t *testing.T) {
	data, err := transfer.FileData(`C:\work\one.txt`, `C:\work with space\two.txt`)
	if err != nil {
		t.Fatal(err)
	}
	if !pasteClipboardFiles(nil, data) {
		t.Fatal("file clipboard was not handled")
	}
	if pasteClipboardFiles(nil, transfer.TextData("hello")) {
		t.Fatal("plain text clipboard must keep the default paste path")
	}
}
