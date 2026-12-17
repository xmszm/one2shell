package shellcmd

import (
	"os"
	"os/exec"
	"runtime"
)

func Bash(shell, script string) *exec.Cmd {
	if runtime.GOOS != "windows" {
		return exec.Command(shell, "-c", script)
	}
	// Windows Git Bash 的长参数可能被截断。仿照 Pi 的传输策略：
	// 命令行固定，脚本经子进程环境传递，执行前清掉临时变量；stdin 留给程序。
	// 这里只接受明确请求 Bash 执行的脚本，不能用它拼接未经处理的普通参数。
	const runner = `eval -- "unset ONE2SHELL_TEST_SCRIPT; ${ONE2SHELL_TEST_SCRIPT?missing script}"`
	cmd := exec.Command(shell, "-c", runner)
	cmd.Env = append(os.Environ(), "ONE2SHELL_TEST_SCRIPT="+script)
	return cmd
}
