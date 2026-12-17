//go:build darwin || linux

package lifecycle

import (
	"fmt"
	"os/exec"
	"syscall"
)

// 不使用主终端的进程组。组号只来自本次启动，不从 UI 或其他进程传入。
type group struct{ id int }

func startGroup(cmd *exec.Cmd) (*group, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pid := cmd.Process.Pid
	pg, err := syscall.Getpgid(pid)
	if err != nil || pg != pid || pg <= 1 {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("expected isolated process group %d, got %d: %v", pid, pg, err)
	}
	return &group{pg}, nil
}

func (g *group) empty() (bool, error) {
	err := syscall.Kill(-g.id, 0)
	if err == syscall.ESRCH {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("query group %d: %w", g.id, err)
	}
	return false, nil
}

func (g *group) force(worker int) error {
	// 没有长期有效的组句柄。兜底前核对至少一个已知成员；不凭过期组号发信号。
	// 启动器可能已被回收；优先核对服务进程本身。
	for _, pid := range []int{worker, g.id} {
		if pid <= 1 {
			continue
		}
		pg, err := syscall.Getpgid(pid)
		if err == syscall.ESRCH {
			continue
		}
		if err != nil {
			return fmt.Errorf("query member %d of group %d: %w", pid, g.id, err)
		}
		if pg == g.id {
			return g.terminate()
		}
	}
	empty, err := g.empty()
	if err != nil || empty {
		return err
	}
	return fmt.Errorf("group %d has no confirmed task member", g.id)
}

func (g *group) terminate() error {
	err := syscall.Kill(-g.id, syscall.SIGKILL)
	if err == syscall.ESRCH {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stop group %d: %w", g.id, err)
	}
	return nil
}

func (g *group) close() error { return nil }
