package lifecycle

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Task 保留系统分组和控制管道，而不是用 PID 重新寻找任务。
type Task struct {
	Launcher int
	Service  endpoint
	control  *os.File
	group    *group
	worker   int // 就绪后保存的内部标识，不从外部停止请求中取值
	reaped   chan struct{}
	once     sync.Once
	forced   bool
	stopErr  error
	exitCode int
}

// StartGated 只给本地实验启动器使用：cmd 必须先从 stdin 读一个字节，再创建子进程。
// 先完成系统分组，避免子程序在 Windows Job 关联前就跑出去了。
func StartGated(cmd *exec.Cmd) (*Task, error) {
	// 显式持有写端：即使启动器提前退出，也能独立控制服务的生命周期。
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	cmd.Stdin = r
	g, err := startGroup(cmd)
	if err != nil {
		w.Close()
		return nil, err
	}
	t := &Task{Launcher: cmd.Process.Pid, control: w, group: g, reaped: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		t.exitCode = cmd.ProcessState.ExitCode()
		close(t.reaped)
	}()
	if _, err = w.Write([]byte{1}); err != nil {
		_ = t.Stop(0)
		return nil, err
	}
	return t, nil
}

// Done 只代表启动器和转发管道已结束，是否还有后代由 Stop 再检查。
func (t *Task) Done() <-chan struct{} { return t.reaped }
func (t *Task) ExitCode() int         { <-t.reaped; return t.exitCode }

func Start(mode string) (*Task, error) {
	switch mode {
	case "normal", "stubborn", "orphan":
	default:
		return nil, fmt.Errorf("unknown fixture mode %q", mode)
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	ready, report, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer ready.Close()
	cmd := exec.Command(exe, "--lab-launcher", mode)
	cmd.Stdout, cmd.Stderr = report, os.Stderr
	t, err := StartGated(cmd)
	report.Close()
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			_ = t.Stop(0)
		}
	}()
	// 不用固定 sleep 判断就绪。真正持有监听端口的子进程回报地址和自己的 PID。
	result := make(chan error, 1)
	go func() { result <- json.NewDecoder(ready).Decode(&t.Service) }()
	select {
	case err := <-result:
		if err != nil {
			return nil, fmt.Errorf("starting service: %w", err)
		}
	case <-time.After(5 * time.Second):
		return nil, fmt.Errorf("no ready message")
	}
	t.worker = t.Service.PID
	if err := t.Ping(); err != nil {
		return nil, err
	}
	success = true
	return t, nil
}

func (t *Task) Ping() error {
	c, err := net.DialTimeout("tcp4", t.Service.Addr, time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(time.Second))
	var pid int
	if _, err := fmt.Fscanln(c, &pid); err != nil {
		return err
	}
	if pid != t.Service.PID {
		return fmt.Errorf("expected service %d, got %d", t.Service.PID, pid)
	}
	return nil
}

// Stop 只处理当前 Task；允许多次点击，但只执行一次。成功必须同时满足：
// 直接子进程被回收，且整个 Job / 进程组已经为空。
func (t *Task) Stop(grace time.Duration) error {
	t.once.Do(func() {
		_ = t.control.Close()
		t.stopErr = errors.Join(t.waitOrForce(grace), t.group.close())
	})
	return t.stopErr
}

func (t *Task) waitOrForce(grace time.Duration) error {
	empty, err := t.waitEmpty(grace)
	if err != nil || empty {
		return err
	}
	t.forced = true
	if err := t.group.force(t.worker); err != nil {
		return err
	}
	empty, err = t.waitEmpty(4 * time.Second)
	if err != nil {
		return err
	}
	if !empty {
		return fmt.Errorf("group of launcher %d did not drain", t.Launcher)
	}
	return nil
}

func (t *Task) waitEmpty(limit time.Duration) (bool, error) {
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	var uncertain error
	for {
		select {
		case <-t.reaped:
			empty, err := t.group.empty()
			// macOS 在进程组退出过程中可能短暂返回 EPERM。只在已经请求
			// 强制停止后重查，不重复发信号，且绝不把权限错误当作组已消失。
			if t.forced && errors.Is(err, os.ErrPermission) {
				uncertain = err
			} else {
				if err != nil || empty {
					return empty, err
				}
				uncertain = nil
			}
		default:
		}
		select {
		case <-deadline.C:
			return false, uncertain
		case <-tick.C:
		}
	}
}
