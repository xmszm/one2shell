package main

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// fakeCursor finds the reverse-video cell a full-screen TUI (for example
// the pi coding agent) draws as its cursor. Such a TUI hides the terminal
// cursor and moves it to the hardware cursor cell only when it reports a
// cursor marker; when it leaves the cursor at the end of the drawn line,
// the input method would otherwise compose at the far right edge. The
// terminal's serialized screen tells us where the visible cursor cell is.
// row is counted from the top of the visible screen.
func fakeCursor(snapshot []byte, rows int) (col, row int, ok bool) {
	type cell struct {
		col, row, width int
	}
	var cells []cell
	r, c := 0, 0
	reverse := false
	maxRow := 0
	s := string(snapshot)
	for i := 0; i < len(s); {
		b := s[i]
		if b == 0x1b {
			if i+1 >= len(s) {
				break
			}
			switch s[i+1] {
			case '[':
				j := i + 2
				for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
					j++
				}
				if j >= len(s) {
					i = len(s)
					break
				}
				params, final := s[i+2:j], s[j]
				switch final {
				case 'm':
					reverse = sgrReverse(s[i:j+1], reverse)
				case 'H', 'f':
					p := csiParams(params)
					r, c = max(0, param(p, 0, 1)-1), max(0, param(p, 1, 1)-1)
				case 'G':
					c = max(0, param(csiParams(params), 0, 1)-1)
				case 'd':
					r = max(0, param(csiParams(params), 0, 1)-1)
				case 'A':
					r = max(0, r-param(csiParams(params), 0, 1))
				case 'B':
					r += param(csiParams(params), 0, 1)
				case 'C':
					c += param(csiParams(params), 0, 1)
				case 'D':
					c = max(0, c-param(csiParams(params), 0, 1))
				case 'E':
					r += param(csiParams(params), 0, 1)
					c = 0
				case 'F':
					r = max(0, r-param(csiParams(params), 0, 1))
					c = 0
				case 'J':
					if param(csiParams(params), 0, 0) == 2 || param(csiParams(params), 0, 0) == 3 {
						cells = cells[:0]
					}
				case 'K':
					n := param(csiParams(params), 0, 0)
					keep := cells[:0]
					for _, x := range cells {
						if x.row == r && ((n == 0 && x.col >= c) || (n == 1 && x.col < c) || n == 2) {
							continue
						}
						keep = append(keep, x)
					}
					cells = keep
				}
				i = j + 1
				continue
			case ']', '_', 'P', '^':
				j := i + 2
				for j < len(s) {
					if s[j] == 0x07 {
						j++
						break
					}
					if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
						j += 2
						break
					}
					j++
				}
				i = j
				continue
			default:
				i += 2
				continue
			}
		}
		if b == '\r' {
			c = 0
			i++
			continue
		}
		if b == '\n' {
			r++
			c = 0
			if r > maxRow {
				maxRow = r
			}
			i++
			continue
		}
		runeValue, size := utf8.DecodeRuneInString(s[i:])
		if runeValue == utf8.RuneError && size == 1 {
			i++
			continue
		}
		w := runeColumns(runeValue)
		if w == 0 {
			i += size
			continue
		}
		if reverse && runeValue >= 0x20 && runeValue != 0x7f {
			cells = append(cells, cell{c, r, w})
		}
		c += w
		if r > maxRow {
			maxRow = r
		}
		i += size
	}
	if len(cells) == 0 {
		return 0, 0, false
	}
	// Group adjacent reverse cells into runs. The cursor is a short run
	// (one cell, or two for a wide character); a longer run is a selection
	// or a highlighted row.
	type run struct{ start, end, row int }
	runs := []run{}
	for _, x := range cells {
		if n := len(runs); n > 0 && runs[n-1].row == x.row && x.col <= runs[n-1].end {
			if x.col+x.width > runs[n-1].end {
				runs[n-1].end = x.col + x.width
			}
			continue
		}
		runs = append(runs, run{x.col, x.col + x.width, x.row})
	}
	for i := len(runs) - 1; i >= 0; i-- {
		rn := runs[i]
		if rn.end-rn.start > 2 {
			continue
		}
		top := max(0, maxRow+1-rows)
		if rn.row < top {
			continue
		}
		return rn.start, rn.row - top, true
	}
	return 0, 0, false
}

func sgrReverse(seq string, reverse bool) bool {
	// seq is ESC [ ... m
	params := strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m")
	if params == "" {
		return false
	}
	for _, part := range strings.Split(params, ";") {
		if part == "" {
			reverse = false
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			continue
		}
		switch n {
		case 0:
			reverse = false
		case 7:
			reverse = true
		case 27:
			reverse = false
		}
	}
	return reverse
}

func csiParams(s string) []int {
	var out []int
	for _, part := range strings.Split(s, ";") {
		n, _ := strconv.Atoi(part)
		out = append(out, n)
	}
	return out
}
func param(p []int, i, def int) int {
	if i < len(p) && p[i] > 0 {
		return p[i]
	}
	return def
}
func runeColumns(r rune) int {
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	if r >= 0x1100 && (r <= 0x115f || r == 0x2329 || r == 0x232a ||
		(r >= 0x2e80 && r <= 0xa4cf) || (r >= 0xac00 && r <= 0xd7a3) ||
		(r >= 0xf900 && r <= 0xfaff) || (r >= 0xfe10 && r <= 0xfe19) ||
		(r >= 0xfe30 && r <= 0xfe6f) || (r >= 0xff00 && r <= 0xff60) ||
		(r >= 0xffe0 && r <= 0xffe6) || (r >= 0x1f300 && r <= 0x1faff) ||
		(r >= 0x20000 && r <= 0x3fffd)) {
		return 2
	}
	return 1
}
