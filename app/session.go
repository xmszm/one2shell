package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"one2shell/research/01-shell-entry/shellcmd"
	"one2shell/research/04-task-ownership/registry"
	"one2shell/research/04.5-pi-chain/bridge"
)

// Only an explicit local invocation runs a command. The listener never accepts commands.
func entry(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "one2shell run <program> [args...]")
		return 2
	}
	if args[0] == "--gate" {
		var gate [1]byte
		if _, err := io.ReadFull(os.Stdin, gate[:]); err != nil || gate[0] != 1 || len(args) < 3 {
			return 125
		}
		var cmd *exec.Cmd
		if args[1] == "-c" {
			shell := "/bin/bash"
			if runtime.GOOS == "windows" {
				shell = filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", "bash.exe")
			}
			cmd = shellcmd.Bash(shell, args[2])
		} else {
			cmd = exec.Command(args[2], args[3:]...)
		}
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
			fmt.Fprintln(os.Stderr, err)
			return 126
		}
		if code := cmd.ProcessState.ExitCode(); code >= 0 {
			return code
		}
		return 125
	}
	addr, key := os.Getenv("ONE2SHELL_ADDR"), os.Getenv("ONE2SHELL_TOKEN")
	if addr == "" || key == "" {
		fmt.Fprintln(os.Stderr, "请从 one2shell 终端内启动任务。")
		return 2
	}
	os.Unsetenv("ONE2SHELL_TOKEN")
	os.Unsetenv("ONE2SHELL_ADDR")
	exe, err := os.Executable()
	if err != nil {
		return 125
	}
	// The panel receives only a short label, never an environment or full script.
	name := filepath.Base(args[1])
	if args[0] == "-c" {
		name = "bash"
	}
	fields := strings.Fields(strings.Join(args[1:], " "))
	if len(fields) > 0 && args[0] == "-c" {
		name = filepath.Base(fields[0])
	}
	if len(fields) > 1 && safeArg.MatchString(fields[1]) {
		name += " " + fields[1]
	}
	if args[0] == "run" && args[1] == exe && len(args) == 4 && args[2] == "--sample" {
		name = "demo " + args[3]
	}
	code, err := bridge.Run(exec.Command(exe, append([]string{"--gate"}, args...)...), name, addr, key, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 125
	}
	return code
}

var safeArg = regexp.MustCompile("^(dev|test|run|start|build|watch|serve|main[.]py|server[.]js)$")
var localPort = regexp.MustCompile(`https?://(?:localhost|127\.0\.0\.1|0\.0\.0\.0):([0-9]{1,5})\b`)

type tab struct {
	shell    *terminal.Terminal
	viewEl   ui.Element
	hasView  bool
	title    *ui.Signal[string]
	listener net.Listener
	token    string
	list     registry.Registry
	owner    registry.Owner
	all      map[*job]bool
	jobs     *ui.Signal[[]*job]
	detail   *ui.Signal[*job]
	panel    *ui.Signal[string]
	closed   bool
}
type job struct {
	ref      registry.Ref
	label    string
	started  time.Time
	conn     net.Conn
	ended    chan error
	log      *terminal.Terminal
	port     *ui.Signal[int]
	state    *ui.Signal[string]
	activity atomic.Uint64
	samples  *ui.Signal[[14]int]
}

func normalizeLF(p []byte, wasCR *bool) []byte {
	var out bytes.Buffer
	for _, b := range p {
		if b == '\n' && !*wasCR {
			out.WriteByte('\r')
		}
		out.WriteByte(b)
		*wasCR = b == '\r'
	}
	return out.Bytes()
}

func tabTitle(title string) string {
	if filepath.IsAbs(title) {
		base := filepath.Base(title)
		if strings.EqualFold(base, "pwsh.exe") || strings.EqualFold(base, "powershell.exe") {
			return "PowerShell"
		}
		return base
	}
	return title
}

func (t *tab) env() []string {
	exe, _ := os.Executable()
	return []string{"ONE2SHELL=" + exe, "ONE2SHELL_ADDR=" + t.listener.Addr().String(), "ONE2SHELL_TOKEN=" + t.token}
}
func (t *tab) close() {
	if t.closed {
		return
	}
	t.closed = true
	if t.listener != nil {
		t.listener.Close()
	}
	for j := range t.all {
		j.conn.Close()
		j.log.Close()
	}
	if t.shell != nil {
		t.shell.Close()
	}
}

func (w *workspace) addTab() {
	if w.closed {
		return
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		w.fail(err)
		return
	}
	var token [32]byte
	rand.Read(token[:])
	p := cfg.Peek()
	if smoke {
		p.Directory, _ = os.Getwd()
	}
	name := p.Shell
	var command []string
	if name == "系统默认" {
		name = "PowerShell"
		if smoke && runtime.GOOS == "windows" {
			command = []string{"powershell.exe", "-NoLogo", "-NoProfile"}
		}
		if runtime.GOOS != "windows" {
			name = filepath.Base(os.Getenv("SHELL"))
			if name == "." {
				name = "Shell"
			}
		}
	} else {
		command = []string{name}
	}
	t := &tab{listener: ln, token: hex.EncodeToString(token[:]), title: ui.NewSignal(name), all: make(map[*job]bool),
		jobs: ui.NewSignalFunc([]*job{}, slices.Equal[[]*job]), detail: ui.NewSignal[*job](nil), panel: ui.NewSignal("")}
	t.owner = t.list.Begin(t.token[:16])
	var created *terminal.Terminal
	opts := terminal.Options{Command: command, Dir: p.Directory, Env: t.env(), Transparent: true, ShellIntegration: true,
		Font: p.font(), Theme: p.termTheme(), Cursor: terminal.CursorStyle(p.Cursor), NoBlink: !p.Blink, CopyOnSelect: p.copyOnSelect(),
		Scrollback: 2 << 20, Padding: terminal.Padding{X: 23, Y: 17}, OnKey: w.key,
		OnPaste: func(d transfer.Data) bool { return pasteClipboardFiles(created, d) },
		OnTitle: func(title string) {
			if title != "" && !smoke {
				w.win.Update(func() {
					if !t.closed {
						t.title.Set(tabTitle(title))
					}
				})
			}
		}, OnExit: func(code int) {
			w.win.Update(func() {
				if !t.closed {
					if code == 0 && len(t.all) == 0 {
						w.remove(t)
					} else {
						t.title.Set(name + " · 已退出")
					}
				}
			})
		}}
	term, err := newMainTerminal(opts)
	created = term
	if err != nil {
		ln.Close()
		w.fail(err)
		return
	}
	t.shell = term
	w.tabs.Set(append(slices.Clone(w.tabs.Peek()), t))
	w.selectTab(t)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go w.observe(t, c)
		}
	}()
}

// This log connection has no input path back to the service.
type readOnly struct{ *io.PipeReader }

func (readOnly) Write(p []byte) (int, error) { return len(p), nil }

func (w *workspace) observe(t *tab, c net.Conn) {
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	// One newline-delimited frame is at most 4 KiB before base64 encoding.
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 8192), 16384)
	var h bridge.Hello
	if !sc.Scan() || json.Unmarshal(sc.Bytes(), &h) != nil || h.Token != t.token || len(h.Label) > 256 {
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	r, pw := io.Pipe()
	defer pw.Close()
	log, err := terminal.New(terminal.Options{Conn: readOnly{r}, Transparent: true, NoClipboardWrite: true, OpenLink: func(link string) bool {
		return !strings.HasPrefix(link, "https://") && !strings.HasPrefix(link, "http://")
	}, NoExitMessage: true, Padding: terminal.Padding{X: 13, Y: 11}, Scrollback: 512 << 10})
	if err != nil {
		return
	}
	j := &job{label: h.Label, started: time.Now(), conn: c, log: log, ended: make(chan error, 1)}
	j.ref = t.list.Add(t.owner, h.Label, h.PID, func(limit time.Duration) error {
		if _, e := c.Write([]byte{1}); e != nil {
			return e
		}
		select {
		case result := <-j.ended:
			return result
		case <-time.After(limit + 4*time.Second):
			return fmt.Errorf("未能确认停止")
		}
	})
	w.win.Update(func() {
		if t.closed || w.closed {
			c.Close()
			log.Close()
			return
		}
		j.state = ui.NewSignal("running")
		j.port = ui.NewSignal(0)
		j.samples = ui.NewSignal([14]int{})
		j.apply(cfg.Peek())
		t.all[j] = true
		if w.delay() == 0 {
			w.reveal(t, j)
		}
	})
	var seq uint64
	var wasCR bool
	var tail string
	var ended bool
	var exit int
	for {
		var f bridge.Frame
		if !sc.Scan() || json.Unmarshal(sc.Bytes(), &f) != nil {
			break
		}
		if f.Stream == "exit" {
			ended = true
			exit = f.Exit
			break
		}
		if f.Stream != "stdout" && f.Stream != "stderr" {
			break
		}
		if f.Seq != seq {
			log.Feed([]byte("\r\n…\r\n"))
		}
		seq = f.Seq + 1
		j.activity.Add(uint64(len(f.Data)))
		if len(tail) < 256 {
			tail += string(f.Data)
			if match := localPort.FindStringSubmatch(tail); match != nil {
				n, _ := strconv.Atoi(match[1])
				if n > 0 && n < 65536 {
					w.win.Update(func() {
						if t.all[j] {
							j.port.Set(n)
						}
					})
				}
				tail = strings.Repeat(" ", 256)
			} else if len(tail) > 128 {
				tail = tail[len(tail)-128:]
			}
		}
		// Pipe 的 LF 不会像 PTY 那样自动回到行首。
		log.Feed(normalizeLF(f.Data, &wasCR))
	}
	if ended {
		j.ended <- nil
	} else {
		j.ended <- io.ErrUnexpectedEOF
	}
	t.list.Complete(j.ref)
	t.list.Forget(j.ref)
	w.win.Update(func() {
		if t.closed || !t.all[j] {
			return
		}
		if !ended {
			j.state.Set("未确认")
			return
		}
		if cfg.Peek().Notify && slices.Contains(t.jobs.Peek(), j) && exit != 130 && !smoke {
			mygoNotify(j.label, exit)
		}
		w.forget(t, j)
	})
}

func (j *job) apply(p preferences) {
	font := p.font()
	font.Size = max(11, font.Size-2)
	j.log.SetFont(font)
	j.log.UseTheme(p.termTheme())
}

func (w *workspace) reveal(t *tab, j *job) {
	if !t.all[j] || slices.Contains(t.jobs.Peek(), j) {
		return
	}
	t.jobs.Set(append(slices.Clone(t.jobs.Peek()), j))
}
func (w *workspace) forget(t *tab, j *job) {
	delete(t.all, j)
	if t.detail.Peek() == j {
		t.detail.Set(nil)
	}
	if slices.Contains(t.jobs.Peek(), j) {
		t.jobs.Set(slices.DeleteFunc(slices.Clone(t.jobs.Peek()), func(x *job) bool { return j == x }))
	}
	j.log.Close()
}
func (w *workspace) delay() time.Duration {
	if smoke {
		return 0
	}
	return time.Duration(cfg.Peek().Delay) * time.Second
}
func (w *workspace) tick() {
	if w.closed {
		return
	}
	now := time.Now()
	for _, t := range w.tabs.Peek() {
		for j := range t.all {
			if now.Sub(j.started) >= w.delay() {
				w.reveal(t, j)
			}
			bars := j.samples.Peek()
			copy(bars[:], bars[1:])
			bars[13] = min(17, int(j.activity.Swap(0)/4))
			j.samples.Set(bars)
		}
	}
	w.clock.Set(now.Unix())
	w.ctx.After(350*time.Millisecond, w.tick)
}

func (w *workspace) samples() {
	t := w.current.Peek()
	if t == nil {
		return
	}
	exe, _ := os.Executable()
	for _, label := range []string{"web", "api"} {
		cmd := exec.Command(exe, "run", exe, "--sample", label)
		cmd.Env = append(os.Environ(), t.env()...)
		go func() {
			if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}()
	}
}

func sampleService() {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return
	}
	fmt.Printf("Listening on http://%s/\n", ln.Addr())
	go func() {
		for now := range time.Tick(time.Second) {
			fmt.Println(now.Format("15:04:05"), "ready")
		}
	}()
	_ = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("GET /")
		fmt.Fprintln(w, "one2shell demo")
	}))
}
