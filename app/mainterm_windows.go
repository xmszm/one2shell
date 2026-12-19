package main

import (
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"

	pty "github.com/aymanbagabas/go-pty"
	"github.com/egoist/mygo/plugins/terminal"
)

func runtimeIsWindows() bool { return true }

// Keep terminal.View responsible for hit testing, mouse encoding, modifiers
// and ordinary scrollback. Only repair the missing ConPTY mode announcement.
func newMainTerminal(opts terminal.Options) (*terminal.Terminal, error) {
	if opts.Conn != nil {
		return terminal.New(opts)
	}
	if err := terminal.Load(); err != nil {
		return nil, err
	}
	command := opts.Command
	if len(command) == 0 {
		for _, name := range []string{"pwsh.exe", "powershell.exe", os.Getenv("COMSPEC"), "cmd.exe"} {
			if path, err := exec.LookPath(name); err == nil {
				command = []string{path}
				break
			}
		}
	}
	if len(command) == 0 {
		return nil, exec.ErrNotFound
	}
	path, err := exec.LookPath(command[0])
	if err != nil {
		return nil, err
	}
	p, err := pty.New()
	if err != nil {
		return nil, err
	}
	cmd := p.Command(path, command[1:]...)
	cmd.Dir = opts.Dir
	if cmd.Dir == "" {
		cmd.Dir, _ = os.UserHomeDir()
	}
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	cmd.Env = append(cmd.Env, opts.Env...)
	if err := cmd.Start(); err != nil {
		p.Close()
		return nil, err
	}
	conn := &consoleConn{Pty: p}
	conn.reader = mouseModeReader{src: p}
	exit := opts.OnExit
	opts.Conn = conn
	opts.ShellIntegration = false // MyGo's local shell integration is for zsh.
	opts.OnExit = func(_ int) {
		if exit != nil {
			exit(int(conn.code.Load()))
		}
	}
	term, err := terminal.New(opts)
	go func() {
		_ = cmd.Wait()
		conn.code.Store(int32(cmd.ProcessState.ExitCode()))
		_ = conn.Close()
	}()
	if err != nil {
		_ = conn.Close()
	}
	return term, err
}

type consoleConn struct {
	pty.Pty
	reader mouseModeReader
	code   atomic.Int32
	once   sync.Once
	closed atomic.Bool
}

func (c *consoleConn) Read(p []byte) (int, error) { return c.reader.Read(p) }
func (c *consoleConn) Resize(cols, rows int) error {
	if c.closed.Load() {
		return io.ErrClosedPipe
	}
	return c.Pty.Resize(cols, rows)
}
func (c *consoleConn) Close() error {
	var err error
	c.once.Do(func() { c.closed.Store(true); err = c.Pty.Close() })
	return err
}
