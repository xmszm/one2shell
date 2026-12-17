package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"one2shell/research/03-lifecycle"
	"one2shell/research/04-task-ownership/registry"
)

func main() {
	lifecycle.RunFixture()
	if err := twoServices(os.Stdout, false); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// 默认演示同一次运行内的两个同名任务；测试还会覆盖分属不同终端的情况。
func twoServices(out io.Writer, separate bool) (err error) {
	var r registry.Registry
	first := r.Begin("T1")
	second := first
	if separate {
		second = r.Begin("T2")
	}
	a, err := lifecycle.Start("normal")
	if err != nil {
		return err
	}
	defer func() {
		if e := a.Stop(time.Second); err == nil {
			err = e
		}
	}()
	ka := r.Add(first, "dev", a.Service.PID, a.Stop)
	b, err := lifecycle.Start("normal")
	if err != nil {
		return err
	}
	defer func() {
		if e := b.Stop(time.Second); err == nil {
			err = e
		}
	}()
	kb := r.Add(second, "dev", b.Service.PID, b.Stop)

	show := func(label string, key registry.Ref, addr string) {
		item, _ := r.Lookup(key)
		fmt.Fprintf(out, "%s  %s / run=%d / task=%d  %s  pid=%d  %s  %s\n", label, item.Terminal, item.Run, item.Task, item.Name, item.PID, addr, item.State)
	}
	fmt.Fprintln(out, "两个同名服务同时运行：")
	show("A", ka, a.Service.Addr)
	show("B", kb, b.Service.Addr)
	if separate {
		if r.Stop(registry.Ref{Owner: first, Task: kb.Task}) != registry.ErrStale {
			return fmt.Errorf("cross-terminal request not rejected")
		}
		if err := b.Ping(); err != nil {
			return err
		}
	}
	if err := r.Stop(ka); err != nil {
		return err
	}
	if err := r.Stop(ka); err != nil {
		return err
	}
	ln, err := net.Listen("tcp4", a.Service.Addr)
	if err != nil {
		return fmt.Errorf("A port not released: %w", err)
	}
	_ = ln.Close()
	if err := b.Ping(); err != nil {
		return fmt.Errorf("B interrupted: %w", err)
	}
	fmt.Fprintln(out, "重复停止 A 后：A 的端口可重新绑定，B 仍由原进程响应。")
	show("A", ka, a.Service.Addr)
	show("B", kb, b.Service.Addr)
	if err := r.Stop(kb); err != nil {
		return err
	}
	fmt.Fprintln(out, "演示结束，已清理 B。")
	return nil
}
