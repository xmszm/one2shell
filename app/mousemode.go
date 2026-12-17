package main

import (
	"bytes"
	"io"
	"regexp"
)

// Windows ConPTY can swallow the mouse request sent with DECSET 1049.
// Pi then receives cursor keys instead of SGR wheel events. Restore reporting
// only for its fullscreen startup handshake, never for a plain alternate
// screen (e.g. less), ordinary shell output, or an existing mouse mode.
const (
	piProbe      = "\x1b[>7u\x1b[?u\x1b]7501;?\x1b\\"
	enableMouse  = "\x1b[?1002h\x1b[?1006h"
	disableMouse = "\x1b[?1002l\x1b[?1006l"
)

var modeSequence = regexp.MustCompile("\\x1b" + `\[\?(?:1049|100[023](?:;1006)?)[hl]|` + regexp.QuoteMeta(piProbe))

type mouseModeReader struct {
	src                     io.Reader
	alt, tracking, restored bool
	// Look behind over a partial escape without delaying the original data.
	tail    []byte
	pending []byte
}

func (r *mouseModeReader) Read(dst []byte) (int, error) {
	if len(r.pending) > 0 {
		n := copy(dst, r.pending)
		r.pending = r.pending[n:]
		return n, nil
	}
	n, err := r.src.Read(dst)
	if n == 0 {
		return n, err
	}
	out := r.repair(dst[:n])
	if len(out) > n {
		n = copy(dst, out)
		r.pending = out[n:]
		if len(r.pending) > 0 {
			err = nil
		}
	}
	return n, err
}

func (r *mouseModeReader) repair(chunk []byte) []byte {
	if len(r.tail) == 0 && !bytes.Contains(chunk, []byte{27}) {
		return chunk
	}
	prev := len(r.tail)
	data := chunk
	if prev != 0 {
		data = append(r.tail, chunk...)
	}
	var out []byte
	last := prev
	for _, m := range modeSequence.FindAllIndex(data, -1) {
		end := m[1]
		if end <= prev {
			continue
		}
		var extra string
		switch string(data[m[0]:end]) {
		case "\x1b[?1049h":
			r.alt = true
		case "\x1b[?1049l":
			if r.restored {
				extra = disableMouse
				r.restored = false
			}
			r.alt = false
		case piProbe:
			if r.alt && !r.tracking && !r.restored {
				extra = enableMouse
				r.restored = true
			}
		default:
			r.tracking = data[end-1] == 'h'
			r.restored = false
		}
		if extra != "" {
			out = append(out, data[last:end]...)
			out = append(out, extra...)
			last = end
		}
	}
	if out != nil {
		out = append(out, data[last:]...)
	}
	tail := data[max(0, len(data)-len(piProbe)+1):]
	if i := bytes.IndexByte(tail, 27); i >= 0 {
		r.tail = append(r.tail[:0], tail[i:]...)
	} else {
		r.tail = r.tail[:0]
	}
	if out != nil {
		return out
	}
	return chunk
}
