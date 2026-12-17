//go:build windows || darwin || linux

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"one2shell/research/02-process-io/journal"

	pty "github.com/aymanbagabas/go-pty"
	"golang.org/x/term"
)

// 在真实 PTY 内通过系统 API 查询尺寸，不读取外部传进来的预期值。
func consoleChild() {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		os.Exit(2)
	}
	report := func() {
		w, h, err := term.GetSize(int(os.Stdout.Fd()))
		if err != nil {
			os.Exit(3)
		}
		fmt.Printf("WINDOW=%dx%d.\n", w, h)
	}
	report()
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "ping" {
		os.Exit(4)
	}
	fmt.Fprintln(os.Stderr, "PONG-FROM-STDERR")
	report()
}

func TestPTY(t *testing.T) {
	if os.Getenv("ONE2SHELL_CONSOLE_CHILD") == "1" {
		consoleChild()
		return
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	p, err := pty.New()
	if err != nil {
		t.Fatal(err)
	}
	closePTY := p.Close
	drained := make(chan struct{})
	defer func() {
		if err := closePTY(); err != nil {
			t.Errorf("closing PTY: %v", err)
		}
		select {
		case <-drained:
		case <-time.After(2 * time.Second):
			t.Error("PTY reader did not stop")
		}
	}()

	// 持续读取同一条 PTY 输出流，包括关闭时的最后一段数据。
	h := journal.New(32)
	go func() {
		defer close(drained)
		defer h.Finish()
		_, _ = io.Copy(h.Writer("pty", io.Discard), p)
	}()
	if err := p.Resize(80, 24); err != nil {
		t.Fatal(err)
	}
	cmd := p.Command(os.Args[0], "-test.run=^TestPTY$")
	cmd.Env = append(os.Environ(), "ONE2SHELL_CONSOLE_CHILD=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer cmd.Process.Kill() // 仅失败时还可能存活；对已 Wait 的进程无效。
	if unix, ok := p.(pty.UnixPty); ok {
		// 子进程已经继承从端。父进程不能继续持有它，否则子进程退出后读端可能始终等不到结束。
		closePTY = unix.Master().Close
		if err := unix.Slave().Close(); err != nil {
			t.Fatal(err)
		}
	}

	var screen strings.Builder
	var cursor uint64
	expect := func(marker string) {
		t.Helper()
		for !strings.Contains(screen.String(), marker) {
			e, err := h.Read(ctx, cursor)
			if err != nil || e.Seq != cursor {
				t.Fatalf("waiting for %q, got %q (%v)", marker, screen.String(), err)
			}
			screen.WriteString(e.Data)
			cursor++
		}
		t.Log(marker)
	}
	expect("WINDOW=80x24.")
	if err := p.Resize(112, 32); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(p, "ping\r"); err != nil {
		t.Fatal(err)
	}
	expect("PONG-FROM-STDERR")
	expect("WINDOW=112x32.")
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
