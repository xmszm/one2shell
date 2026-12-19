package main

import "testing"

func TestFakeCursorFromSnapshot(t *testing.T) {
	snap := []byte("\x1b[?25l\x1b[1;1Hhello\r\nsecond\r\na\x1b[7m \x1b[27m   \r\nfooter")
	col, row, ok := fakeCursor(snap, 4)
	if !ok || col != 1 || row != 2 {
		t.Fatalf("fakeCursor = %d,%d,%v; want 1,2,true", col, row, ok)
	}
	// A long reverse-video selection is not a cursor.
	plain := []byte("\x1b[31mselected text\x1b[0m\r\nplain")
	if _, _, ok := fakeCursor(plain, 2); ok {
		t.Fatal("plain reverse text was treated as a cursor")
	}
	selected := []byte("\x1b[7mselected\x1b[0m\r\nplain")
	if _, _, ok := fakeCursor(selected, 2); ok {
		t.Fatal("a selection was treated as a cursor")
	}
	// The cursor may be a highlighted character, including a wide one.
	wide := []byte("你\x1b[7m好\x1b[27m吗")
	col, row, ok = fakeCursor(wide, 1)
	if !ok || col != 2 || row != 0 {
		t.Fatalf("wide fakeCursor = %d,%d,%v; want 2,0,true", col, row, ok)
	}
}
