package registry

import (
	"errors"
	"sync"
	"time"
)

// 终端 → 一次运行 → 一次任务。界面带回整个引用，名称、PID、端口只用于显示。
type Owner struct {
	Terminal string
	Run      uint64
}

type Ref struct {
	Owner
	Task uint64
}

type Record struct {
	Ref
	Name  string
	PID   int
	State string
}

type entry struct {
	Record
	stop func(time.Duration) error
}

// 本实验只保存在本次进程内；ID 不跨应用重启。
type Registry struct {
	mu      sync.Mutex
	serial  uint64
	entries map[uint64]*entry
}

func (r *Registry) Begin(terminal string) Owner {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.serial++
	return Owner{terminal, r.serial}
}

func (r *Registry) Add(o Owner, name string, pid int, stop func(time.Duration) error) Ref {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.entries == nil {
		r.entries = make(map[uint64]*entry)
	}
	r.serial++
	key := Ref{o, r.serial}
	r.entries[key.Task] = &entry{Record{key, name, pid, "running"}, stop}
	return key
}

func (r *Registry) Lookup(key Ref) (Record, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.entries[key.Task]
	if e == nil || e.Ref != key {
		return Record{}, false
	}
	return e.Record, true
}

var ErrStale = errors.New("unknown task or mismatched owner")
var ErrBusy = errors.New("task already stopping")

func (r *Registry) Stop(key Ref) error {
	r.mu.Lock()
	e := r.entries[key.Task]
	if e == nil || e.Ref != key {
		r.mu.Unlock()
		return ErrStale
	}
	switch e.State {
	case "stopped", "exited":
		r.mu.Unlock()
		return nil
	case "stopping":
		r.mu.Unlock()
		return ErrBusy
	case "unconfirmed":
		r.mu.Unlock()
		return errors.New("previous stop failed; verify the service first")
	}
	e.State = "stopping"
	stop := e.stop
	r.mu.Unlock()

	// 系统调用可能需要等待。不能锁住整个表，否则 B 也会失去响应。
	err := stop(2 * time.Second)
	r.mu.Lock()
	defer r.mu.Unlock()
	e.stop = nil
	if err != nil {
		e.State = "unconfirmed"
		return err
	}
	e.State = "stopped"
	return nil
}

// Forget is used by a live-only view once a connection is finished. Old IDs
// remain invalid. A Stop already in progress holds its own entry reference.
func (r *Registry) Forget(key Ref) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.entries[key.Task]; e != nil && e.Ref == key {
		delete(r.entries, key.Task)
	}
}

// Complete 保留自然退出记录。停止中的结果仍由 Stop 的回调确认。
func (r *Registry) Complete(key Ref) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.entries[key.Task]; e != nil && e.Ref == key && e.State == "running" {
		e.State = "exited"
		e.stop = nil
	}
}
