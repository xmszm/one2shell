package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"one2shell/research/02-process-io/journal"
)

// 测试时用当前测试二进制扮演两个固定的子程序，无须安装额外命令。
func TestMain(m *testing.M) {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "--worker":
			main()
			return
		case "--burst":
			os.Stdout.Write(payload())
			fmt.Fprint(os.Stderr, "error-channel")
			os.Exit(23)
		}
	}
	os.Exit(m.Run())
}

func payload() []byte {
	return bytes.Repeat([]byte{0, 1, 2, 255, 'x', '\r', '\n', 'z'}, 256*1024)
}

func TestLiveDetachAndReplay(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var trace bytes.Buffer
	if err := demo(ctx, &trace); err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + trace.String())
}

func TestStalledViewer(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	history := journal.New(8)
	var out, diagnostics bytes.Buffer
	// 整个执行期间观察者一次也不读。调用者必须拿到所有原始字节和真实退出码。
	cmd := exec.CommandContext(ctx, os.Args[0], "--burst")
	err := journal.RunPipe(cmd, &out, &diagnostics, history)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 23 {
		t.Fatalf("unexpected exit: %v", err)
	}
	if !bytes.Equal(out.Bytes(), payload()) || diagnostics.String() != "error-channel" {
		t.Fatal("corrupt caller output")
	}

	e, err := history.Read(ctx, 0)
	if err != nil || e.Seq == 0 {
		t.Fatalf("missing gap: seq=%d err=%v", e.Seq, err)
	}
	t.Logf("caller: %d bytes, exit 23; viewer skipped %d chunks, retained 8", out.Len(), e.Seq)
	for i := range 8 {
		item, err := history.Read(ctx, e.Seq+uint64(i))
		if err != nil || item.Seq != e.Seq+uint64(i) || len(item.Data) > journal.ChunkSize {
			t.Fatalf("bad chunk %d: %v", i, err)
		}
	}
	if _, err := history.Read(ctx, e.Seq+8); err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestIndependentCursors(t *testing.T) {
	h := journal.New(2)
	h.Append("stdout", []byte("A"))
	h.Append("stderr", []byte("B"))
	first, _ := h.Read(t.Context(), 0)
	h.Append("stdout", []byte("C"))
	h.Finish()
	a, _ := h.Read(t.Context(), first.Seq+1)
	b, _ := h.Read(t.Context(), 0)
	if first.Data != "A" || a != b || b != (journal.Event{Seq: 1, Stream: "stderr", Data: "B"}) {
		t.Fatal(first, a, b)
	}
	c, _ := h.Read(t.Context(), 2)
	if c.Data != "C" {
		t.Fatal(c)
	}
}
