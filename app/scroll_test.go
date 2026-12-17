package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

func scrollSetup(t *testing.T, opts terminal.Options, panel bool) (*ui.Tester, *terminal.Terminal) {
	t.Helper()
	if os.Getenv("MYGO_GHOSTTY_VT") == "" && runtime.GOOS == "windows" {
		if dll, err := filepath.Abs("../build/ghostty-vt.dll"); err == nil {
			if _, err := os.Stat(dll); err == nil {
				t.Setenv("MYGO_GHOSTTY_VT", dll)
			}
		}
	}
	prev, old := cfg, smoke
	smoke = true
	p := defaults()
	cfg = ui.NewSignal(p)
	t.Cleanup(func() { cfg = prev; smoke = old })
	w := newWorkspace()
	opts.Transparent = true
	opts.ShellIntegration = true
	opts.Theme = p.termTheme()
	opts.Font = p.font()
	opts.NoBlink = true
	opts.Scrollback = 8 << 20
	opts.Padding = terminal.Padding{X: 23, Y: 17}
	opts.OnKey = w.key
	term, err := newMainTerminal(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })
	show := ""
	if panel {
		show = "pin"
	}
	tab1 := &tab{shell: term, title: ui.NewSignal("main"), jobs: ui.NewSignalFunc([]*job{}, slices.Equal[[]*job]), detail: ui.NewSignal[*job](nil), panel: ui.NewSignal(show)}
	w.tabs.Set([]*tab{tab1})
	w.current.Set(tab1)
	tt := ui.NewTester(w.view, 980, 500)
	t.Cleanup(tt.Close)
	tt.Advance(300 * time.Millisecond)
	return tt, term
}

func TestScrollMain(t *testing.T) {
	for _, panel := range []bool{false, true} {
		t.Run(fmt.Sprint(panel), func(t *testing.T) {
			r, pw := io.Pipe()
			defer pw.Close()
			var scrolled int
			tt, term := scrollSetup(t, terminal.Options{Conn: readOnly{r}, OnScroll: func(d int) bool { scrolled += d; return false }}, panel)
			var lines strings.Builder
			for i := range 120 {
				fmt.Fprintf(&lines, "line %03d\r\n", i)
			}
			term.Feed([]byte(lines.String()))
			tt.Advance(100 * time.Millisecond)
			pt := ui.Point{X: 160, Y: 205}
			tt.MoveTo(pt)
			tt.Frame()
			before := bytes.Clone(tt.Image().Pix)
			tt.Wheel(pt, 0, -99, false, 0)
			tt.Advance(70 * time.Millisecond)
			t.Logf("scrolled=%d changed=%t", scrolled, !bytes.Equal(tt.Image().Pix, before))
			if scrolled >= 0 || bytes.Equal(tt.Image().Pix, before) {
				t.Errorf("main did not scroll")
			}
		})
	}
}

func TestMouseModeReader(t *testing.T) {
	const enterAlt = "\x1b[?1049h"
	const leaveAlt = "\x1b[?1049l"
	const mouse = "\x1b[?1003;1006h"
	const first = enterAlt + "中文" + piProbe
	cases := []struct{ input, want string }{
		{first + "Hello" + leaveAlt + "PS", first + enableMouse + "Hello" + leaveAlt + disableMouse + "PS"},
		{first + piProbe + leaveAlt, first + enableMouse + piProbe + leaveAlt + disableMouse},
		{piProbe, piProbe},
		{mouse + first + leaveAlt, mouse + first + leaveAlt},
		{enterAlt + "vim" + leaveAlt, enterAlt + "vim" + leaveAlt},
		{enterAlt + enableMouse + piProbe + disableMouse + leaveAlt, enterAlt + enableMouse + piProbe + disableMouse + leaveAlt},
	}
	for _, tc := range cases {
		for _, size := range []int{1, 4, 16, 33, 32768} {
			r := &mouseModeReader{src: strings.NewReader(tc.input)}
			var buf bytes.Buffer
			if _, err := io.CopyBuffer(struct{ io.Writer }{&buf}, r, make([]byte, size)); err != nil {
				t.Fatal(err)
			}
			if buf.String() != tc.want {
				t.Fatalf("chunk %d: got %q; want %q", size, buf.String(), tc.want)
			}
		}
	}
}

func waitScreen(t *testing.T, tt *ui.Tester, term *terminal.Terminal, contains string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if strings.Contains(term.Text(), contains) {
			tt.Advance(80 * time.Millisecond)
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	text := term.Text()
	t.Fatalf("did not see %q: %q", contains, text[max(0, len(text)-190):])
}

// Optional end-to-end test. Uses only pi-tui's renderer with generated lines,
// no agent session, user extensions, history, credentials or model requests.
func TestScrollPi(t *testing.T) {
	if os.Getenv("ONE2SHELL_TEST_TUI") == "" {
		t.Skip("set ONE2SHELL_TEST_TUI to the file: URL of pi-tui/dist/terminal.js")
	}
	const src = `
 const {TuiAltScreen,ProcessTerminal}=await import(new URL("index.js",process.env.ONE2SHELL_TEST_TUI));
 const tui=new TuiAltScreen(new ProcessTerminal(),false,undefined,{wheelScrollLines:"auto"});
 tui.addChild({render(){return Array.from({length:160},(_,i)=>"history-line-"+String(i).padStart(3,"0"))},invalidate(){}});
 tui.start();
 const quit=async data=>{
   if(String(data).includes("q")){
     process.stdin.off("data",quit);
     await tui.terminal.drainInput(300,35);
     tui.stop();
     process.exit(0);
   }
 };
 process.stdin.on("data",quit);
 setTimeout(()=>process.exit(2),20000).unref();
 `
	for _, panel := range []bool{false, true} {
		t.Run(fmt.Sprintf("sidebar=%v", panel), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "pi.mjs")
			if err := os.WriteFile(path, []byte(src), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := []string{"node", path}
			if runtime.GOOS == "windows" {
				shell, err := exec.LookPath("pwsh.exe")
				if err != nil {
					shell = "powershell.exe"
				}
				cmd = []string{shell, "-NoLogo", "-NoProfile", "-NoExit", "-Command", "node '" + strings.ReplaceAll(path, "'", "''") + "'; 1..90 | ForEach-Object { Write-Host ('shell-line-' + $_) }"}
			}
			scroll := 0
			tt, term := scrollSetup(t, terminal.Options{Command: cmd, OnScroll: func(n int) bool { scroll += n; return false }}, panel)
			waitScreen(t, tt, term, "history-line-159")
			start := strings.TrimSpace(term.Text())
			point := ui.Point{X: 168, Y: 240}
			tt.MoveTo(point)
			first := strings.Split(start, "\n")[0]
			var row int
			if _, err := fmt.Sscanf(first, "history-line-%d", &row); err != nil || row < 2 {
				t.Fatal(first)
			}
			if panel {
				tt.Wheel(ui.Point{X: 880, Y: 180}, 0, -99, false, 0)
				tt.Advance(80 * time.Millisecond)
				if strings.TrimSpace(term.Text()) != start {
					t.Fatal("wheel in sidebar moved main screen")
				}
			}
			tt.Wheel(point, 0, -99, false, 0)
			waitScreen(t, tt, term, fmt.Sprintf("history-line-%03d", row-1))
			t.Logf("first visible: %s -> %s", first, strings.Split(strings.TrimSpace(term.Text()), "\n")[0])
			if strings.Contains(term.Text(), "history-line-159") {
				t.Fatal("still at bottom")
			}
			tt.Wheel(point, 0, 396, false, 0)
			waitScreen(t, tt, term, "history-line-159")
			if scroll != 0 {
				t.Fatal("wheel was also routed to scrollback")
			}
			tt.Scroll(point, 0, -96)
			waitScreen(t, tt, term, fmt.Sprintf("history-line-%03d", row-1))
			if runtime.GOOS == "windows" {
				term.Send([]byte("q"))
				waitScreen(t, tt, term, "shell-line-90")
				tt.Wheel(point, 0, -99, false, 0)
				if scroll >= 0 {
					t.Fatal("shell didn't regain the wheel after Pi")
				}
			}
		})
	}
}

func TestScrollPowerShell(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	for _, sh := range []string{"powershell.exe", "pwsh.exe"} {
		t.Run(sh, func(t *testing.T) {
			if _, err := exec.LookPath(sh); err != nil {
				t.Skip("not installed")
			}
			rows := 0
			tt, term := scrollSetup(t, terminal.Options{Command: []string{sh, "-NoLogo", "-NoProfile", "-NoExit", "-Command", "1..120 | ForEach-Object {Write-Host ('row{0:000}' -f $_)}"}, OnScroll: func(n int) bool { rows += n; return false }}, false)
			waitScreen(t, tt, term, "row120")
			tt.Wheel(ui.Point{X: 168, Y: 240}, 0, -99, false, 0)
			if rows != -3 {
				t.Fatalf("scroll rows: %d", rows)
			}
		})
	}
}
