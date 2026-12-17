package lifecycle

import (
	"net"
	"os"
	"testing"
	"time"
)

func TestMain(m *testing.M) { RunFixture(); os.Exit(m.Run()) }

func start(t *testing.T, mode string) *Task {
	t.Helper()
	task, err := Start(mode)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := task.Stop(time.Second); err != nil {
			t.Error(err)
		}
	})
	return task
}

func assertReleased(t *testing.T, task *Task) {
	t.Helper()
	if err := task.Ping(); err == nil {
		t.Fatal("service still reachable")
	}
	ln, err := net.Listen("tcp4", task.Service.Addr)
	if err != nil {
		t.Fatalf("could not reclaim %s: %v", task.Service.Addr, err)
	}
	ln.Close()
}

func TestStopOnlyA(t *testing.T) {
	for _, mode := range []string{"normal", "stubborn", "orphan"} {
		t.Run(mode, func(t *testing.T) {
			a := start(t, mode)
			b := start(t, "normal")
			if a.Service.Addr == b.Service.Addr || a.Service.PID == b.Service.PID {
				t.Fatal("not two distinct tasks")
			}
			if mode == "orphan" {
				select {
				case <-a.reaped:
					t.Log("A launcher already exited")
				case <-time.After(3 * time.Second):
					t.Fatal("launcher did not exit early")
				}
			}
			if err := a.Ping(); err != nil {
				t.Fatal(err)
			}
			t.Logf("session=%d A=%d -> %d %s B=%d -> %d %s", os.Getpid(),
				a.Launcher, a.Service.PID, a.Service.Addr, b.Launcher, b.Service.PID, b.Service.Addr)
			grace := 150 * time.Millisecond
			if mode == "normal" {
				grace = 2 * time.Second
			}
			if err := a.Stop(grace); err != nil {
				t.Fatal(err)
			}
			if a.forced != (mode != "normal") {
				t.Fatalf("unexpected fallback: %t", a.forced)
			}
			assertReleased(t, a)
			if err := a.Stop(0); err != nil {
				t.Fatal(err)
			}
			if err := b.Ping(); err != nil {
				t.Fatalf("B interrupted: %v", err)
			}
			t.Logf("A forced=%t; A port reclaimed; B still replies as %d", a.forced, b.Service.PID)
			if err := b.Stop(2 * time.Second); err != nil {
				t.Fatal(err)
			}
			assertReleased(t, b)
		})
	}
}
