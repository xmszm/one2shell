package lifecycle

import (
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 每个任务一个匿名 Job。不是整个终端共用一个 Job。
type group struct{ job windows.Handle }

func startGroup(cmd *exec.Cmd) (*group, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	// 启动器仍在等启动信号，分组成功前不会派生子进程。
	var assignErr error
	err = cmd.Process.WithHandle(func(h uintptr) {
		assignErr = windows.AssignProcessToJobObject(job, windows.Handle(h))
	})
	if err == nil {
		err = assignErr
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		windows.CloseHandle(job)
		return nil, err
	}
	return &group{job}, nil
}

func (g *group) empty() (bool, error) {
	// JobObjectBasicProcessIdList：头部两个 DWORD，之后是进程 ID 数组。
	var list struct {
		assigned, returned uint32
		pids               [8]uintptr
	}
	err := windows.QueryInformationJobObject(g.job, windows.JobObjectBasicProcessIdList,
		uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil)
	if err == windows.ERROR_MORE_DATA {
		return false, nil
	}
	return list.assigned == 0, err
}

func (g *group) force(_ int) error { return windows.TerminateJobObject(g.job, 1) }
func (g *group) close() error      { return windows.CloseHandle(g.job) }
