// one2shell 实验 02：本程序同时扮演调用者、观察者和只用于演示的子程序。
package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"one2shell/research/02-process-io/journal"
)

const prompt = "等待输入> "

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--worker" {
		// 没有换行，且只有收到输入后才会继续。不能靠等退出或按行读取通过实验。
		fmt.Print(prompt)
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			os.Exit(2)
		}
		fmt.Printf("收到：%s", line)
		fmt.Fprint(os.Stderr, "诊断：子程序已完成\n")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := demo(ctx, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func demo(ctx context.Context, trace io.Writer) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, exe, "--worker")
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}

	history := journal.New(16)
	var out, diagnostics bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- journal.RunPipe(cmd, &out, &diagnostics, history) }()
	defer input.Close()

	// 首条提示可能分成多块。此时尚未向子程序写任何内容。
	viewer, detach := context.WithCancel(ctx)
	defer detach()
	var first strings.Builder
	var cursor uint64
	for first.Len() < len(prompt) {
		e, err := history.Read(viewer, cursor)
		if err != nil {
			return fmt.Errorf("等待提示: %w", err)
		}
		first.WriteString(e.Data)
		cursor = e.Seq + 1
	}
	// relay 先写调用者，再发布事件。子程序仍在等输入，不会并发改写 out。
	if first.String() != prompt || out.String() != prompt {
		return fmt.Errorf("首段内容不一致")
	}
	fmt.Fprintf(trace, "1  调用者已收到：%q\n2  观察者已收到：%q（子程序仍在等输入）\n", out.String(), first.String())
	detach()
	if _, err := history.Read(viewer, cursor); err != context.Canceled {
		return fmt.Errorf("观察者断开异常: %v", err)
	}
	fmt.Fprintln(trace, "3  观察者已断开，调用者现在发送：你好")
	if _, err := io.WriteString(input, "你好\n"); err != nil {
		return err
	}
	if err := <-done; err != nil {
		return err
	}
	if out.String() != prompt+"收到：你好\n" || diagnostics.String() != "诊断：子程序已完成\n" {
		return fmt.Errorf("调用者的数据不完整")
	}

	// 从断开时的序号续读，按通道拼接后才解码中文。
	replay := map[string]string{}
	for {
		e, err := history.Read(ctx, cursor)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if e.Seq != cursor {
			return fmt.Errorf("历史被覆盖")
		}
		replay[e.Stream] += e.Data
		cursor++
	}
	if first.String()+replay["stdout"] != out.String() || replay["stderr"] != diagnostics.String() {
		return fmt.Errorf("回放与调用者数据不一致")
	}
	fmt.Fprintf(trace, "4  重新查看，补回 stdout：%q，stderr：%q\n5  退出码 0，两路回放均与调用者一致。\n", replay["stdout"], replay["stderr"])
	return nil
}
