// one2shell 第 4.5 阶段。固定实验场景：只允许 2 个本机服务和 2 条探针命令。
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"one2shell/research/01-shell-entry/shellcmd"
	"one2shell/research/04.5-pi-chain/bridge"
)

var labels = map[string]string{
	`"$LAB_NODE" service.cjs A`:            "A",
	`"$LAB_NODE" service.cjs B`:            "B",
	"printf 'still-alive'":                 "C",
	"printf 'expected-error' >&2; exit 23": "D",
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--panel" {
		if err := panel(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) != 3 || labels[os.Args[2]] == "" || !filepath.IsAbs(os.Getenv("LAB_BASH")) {
		fmt.Fprintln(os.Stderr, "one2shell: expected lab command and absolute LAB_BASH")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "--gate":
		os.Exit(launch(os.Args[2]))
	case "-c":
		code, err := proxy(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, "one2shell:", err)
			os.Exit(125)
		}
		os.Exit(code)
	default:
		os.Exit(2)
	}
}

// 分组内的启动器。控制管道只用于启动握手，真实命令的 stdin 仍为空。
func launch(script string) int {
	var gate [1]byte
	if _, err := io.ReadFull(os.Stdin, gate[:]); err != nil || gate[0] != 1 {
		return 125
	}
	cmd := shellcmd.Bash(os.Getenv("LAB_BASH"), script)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
		fmt.Fprintln(os.Stderr, err)
		return 126
	}
	code := cmd.ProcessState.ExitCode()
	if code < 0 {
		return 125
	}
	return code
}

func proxy(script string) (int, error) {
	addr, token := os.Getenv("LAB_PANEL"), os.Getenv("LAB_TOKEN")
	os.Unsetenv("LAB_PANEL")
	os.Unsetenv("LAB_TOKEN")
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	return bridge.Run(exec.Command(exe, "--gate", script), labels[script], addr, token, 18*time.Second)
}
