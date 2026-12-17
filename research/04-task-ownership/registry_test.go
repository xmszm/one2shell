package main

import (
	"errors"
	"os"
	"testing"
	"time"

	"one2shell/research/03-lifecycle"
	"one2shell/research/04-task-ownership/registry"
)

func TestMain(m *testing.M) { lifecycle.RunFixture(); os.Exit(m.Run()) }

func TestSameNames(t *testing.T) {
	for _, separate := range []bool{false, true} {
		if err := twoServices(os.Stdout, separate); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReusedPIDAndStaleOwner(t *testing.T) {
	var r registry.Registry
	old := r.Begin("T1")
	var stopsA, stopsB int
	a := r.Add(old, "dev", 42, func(time.Duration) error { stopsA++; return nil })
	if err := r.Stop(a); err != nil {
		t.Fatal(err)
	}
	current := r.Begin("T1")
	b := r.Add(current, "dev", 42, func(time.Duration) error { stopsB++; return nil })
	if r.Stop(registry.Ref{Owner: old, Task: b.Task}) != registry.ErrStale {
		t.Fatal("wrong run accepted")
	}
	if r.Stop(a) != nil {
		t.Fatal("repeated stop failed")
	}
	before, _ := r.Lookup(a)
	after, _ := r.Lookup(b)
	if stopsA != 1 || stopsB != 0 || before.State != "stopped" || after.State != "running" {
		t.Fatal(before, after, stopsA, stopsB)
	}
}

func TestPendingAndFailedStop(t *testing.T) {
	var r registry.Registry
	o := r.Begin("T1")
	entered, release := make(chan struct{}), make(chan struct{})
	failure := errors.New("not confirmed")
	a := r.Add(o, "dev", 1, func(time.Duration) error { close(entered); <-release; return failure })
	b := r.Add(o, "dev", 2, func(time.Duration) error { return nil })
	finished := make(chan error, 1)
	go func() { finished <- r.Stop(a) }()
	<-entered
	if r.Stop(a) != registry.ErrBusy {
		t.Error("concurrent stop was not rejected")
	}
	if err := r.Stop(b); err != nil {
		t.Error(err)
	}
	close(release)
	if <-finished != failure {
		t.Fatal("failure was hidden")
	}
	info, _ := r.Lookup(a)
	if info.State != "unconfirmed" {
		t.Fatal(info)
	}
}
