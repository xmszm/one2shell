package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"time"

	"one2shell/research/02-process-io/journal"
	"one2shell/research/03-lifecycle"
)

type Hello struct {
	Token, Label string
	PID          int
}
type Frame struct {
	Stream string
	Seq    uint64
	Data   []byte
	Exit   int
}

// Run forwards a local command to its caller and sends a separate, bounded copy
// to the session. The control connection accepts only a stop byte, never commands.
func Run(cmd *exec.Cmd, label, addr, token string, timeout time.Duration) (int, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" || len(token) != 64 {
		return 0, fmt.Errorf("invalid local session")
	}
	conn, err := net.DialTimeout("tcp4", addr, 2*time.Second)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var deadline <-chan time.Time
	if timeout > 0 {
		deadline = time.After(timeout)
	}
	h := journal.New(64)
	cmd.Stdout = h.Writer("stdout", os.Stdout)
	cmd.Stderr = h.Writer("stderr", os.Stderr)
	task, err := lifecycle.StartGated(cmd)
	if err != nil {
		return 0, err
	}
	defer task.Stop(0)

	enc := json.NewEncoder(conn)
	if err := enc.Encode(Hello{token, label, task.Launcher}); err != nil {
		return 0, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sent := make(chan error, 1)
	go func() {
		for seq := uint64(0); ; seq++ {
			item, err := h.Read(ctx, seq)
			if err == io.EOF {
				sent <- nil
				return
			}
			if err != nil {
				sent <- fmt.Errorf("observer read failed at %d", seq)
				return
			}
			seq = item.Seq
			if err := enc.Encode(Frame{Stream: item.Stream, Seq: seq, Data: []byte(item.Data)}); err != nil {
				sent <- err
				return
			}
		}
	}()
	stop := make(chan bool, 1)
	go func() {
		var b [1]byte
		_, err := io.ReadFull(conn, b[:])
		stop <- err == nil && b[0] == 1
	}()
	requested := false
	select {
	case <-task.Done():
	case requested = <-stop:
		if !requested {
			return 0, fmt.Errorf("session disconnected")
		}
	case <-deadline:
		return 0, fmt.Errorf("execution timeout")
	}
	// 非交互命令由系统分组停止。正常完成则只回收资源。
	if err := task.Stop(100 * time.Millisecond); err != nil {
		return 0, err
	}
	h.Finish()
	if err := <-sent; err != nil {
		return 0, err
	}
	code := task.ExitCode()
	if requested {
		code = 130 // 本实验约定：用户取消，不伪装成命令成功。
	}
	if code < 0 {
		code = 125
	}
	return code, enc.Encode(Frame{Stream: "exit", Exit: code})
}
