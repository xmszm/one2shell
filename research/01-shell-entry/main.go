// one2shell 实验 01：只处理显式指定的 Bash -c 调用，不解析 Shell 语法。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"one2shell/research/01-shell-entry/shellcmd"
)

func main() { os.Exit(run()) }

func run() int {
	shell := os.Getenv("ONE2SHELL_TEST_BASH")
	if !filepath.IsAbs(shell) || len(os.Args) != 3 || os.Args[1] != "-c" {
		fmt.Fprintln(os.Stderr, "one2shell: expected absolute ONE2SHELL_TEST_BASH and -c <command>")
		return 2
	}

	// 测试器的元数据不传给真实程序。标准流直接继承，不混入事件日志。
	events := os.Getenv("ONE2SHELL_TEST_EVENTS")
	os.Unsetenv("ONE2SHELL_TEST_BASH")
	os.Unsetenv("ONE2SHELL_TEST_EVENTS")
	cmd := shellcmd.Bash(shell, os.Args[2])
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "one2shell: cannot start bash:", err)
		return 126
	}
	record(events, "started", cmd.Process.Pid, nil)
	err := cmd.Wait()
	exit := cmd.ProcessState.ExitCode()
	if exit < 0 {
		// 实验仅处理正常退出；信号与取消交给后续生命周期实验。
		fmt.Fprintln(os.Stderr, "one2shell: abnormal exit:", err)
		exit = 125
	}
	record(events, "exited", cmd.Process.Pid, &exit)
	return exit
}

// 仅在测试时启用。独立事件流，不记录命令正文、环境、工作目录和输出。
func record(path, state string, pid int, code *int) {
	if path == "" {
		return
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return // 事件缺失由验证器报错，不影响真实命令的结果。
	}
	defer file.Close()
	_ = json.NewEncoder(file).Encode(struct {
		State string `json:"state"`
		PID   int    `json:"shellPid"`
		Exit  *int   `json:"exitCode,omitempty"`
	}{state, pid, code})
}
