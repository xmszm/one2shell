// Package lifecycle 只启动当前测试程序的两个固定角色，不接收任意命令或外部 PID。
package lifecycle

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"time"
)

// 每个测试二进制在 TestMain 先调用此函数。只有固定的两个角色会走这里。
func RunFixture() {
	if len(os.Args) != 3 {
		return
	}
	role, mode := os.Args[1], os.Args[2]
	if role != "--lab-launcher" && role != "--lab-service" {
		return
	}
	// 即使测试程序意外退出，实验服务也不会无限驻留。
	time.AfterFunc(30*time.Second, func() { os.Exit(70) })
	var err error
	if role == "--lab-launcher" {
		err = launch(mode)
	} else {
		err = serve(mode)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func launch(mode string) error {
	var gate [1]byte
	if _, err := io.ReadFull(os.Stdin, gate[:]); err != nil || gate[0] != 1 {
		return fmt.Errorf("start cancelled")
	}
	child := exec.Command(os.Args[0], "--lab-service", mode)
	child.Stdin, child.Stdout, child.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := child.Start(); err != nil {
		return err
	}
	if mode == "orphan" {
		return child.Process.Release()
	}
	return child.Wait()
}

type endpoint struct {
	PID  int
	Addr string
}

func serve(mode string) error {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	if err := json.NewEncoder(os.Stdout).Encode(endpoint{os.Getpid(), ln.Addr().String()}); err != nil {
		return err
	}
	if mode == "normal" {
		// 父程序关闭写端表示请求结束。其他模式故意不响应，以验证超时兜底。
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			_ = ln.Close()
		}()
	}
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		_ = c.SetDeadline(time.Now().Add(time.Second))
		_, _ = fmt.Fprintln(c, os.Getpid())
		// 先让客户端关连接，避免服务端 TIME_WAIT 干扰重新绑定实验。
		_, _ = io.Copy(io.Discard, c)
		_ = c.Close()
	}
}
