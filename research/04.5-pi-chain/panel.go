package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"one2shell/research/04-task-ownership/registry"
	"one2shell/research/04.5-pi-chain/bridge"
)

// 只在本机接收实验代理的事件。停止操作来自父进程 stdin，不接受网络命令。
func panel() error {
	token := os.Getenv("LAB_TOKEN")
	if len(token) != 64 {
		return fmt.Errorf("missing session token")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	var tasks registry.Registry
	owner := tasks.Begin("lab")
	output := json.NewEncoder(os.Stdout)
	if err := output.Encode(map[string]string{"address": ln.Addr().String()}); err != nil {
		return err
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go observe(c, token, &tasks, owner)
		}
	}()
	in := json.NewDecoder(os.Stdin)
	for {
		var key registry.Ref
		if err := in.Decode(&key); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		err := tasks.Stop(key)
		state, _ := tasks.Lookup(key)
		reply := map[string]any{"ack": key, "state": state.State}
		if err != nil {
			reply["error"] = err.Error()
		}
		if err := output.Encode(reply); err != nil {
			return err
		}
	}
}

func observe(c net.Conn, token string, tasks *registry.Registry, owner registry.Owner) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(25 * time.Second))
	// 只收有限的实验帧；每个 JSON 消息使用一次完整的 os.Stdout.Write。
	dec := json.NewDecoder(io.LimitReader(c, 1<<20))
	var h bridge.Hello
	if dec.Decode(&h) != nil || h.Token != token {
		return
	}
	ended := make(chan error, 1)
	key := tasks.Add(owner, h.Label, h.PID, func(limit time.Duration) error {
		if _, err := c.Write([]byte{1}); err != nil {
			return err
		}
		select {
		case err := <-ended:
			return err
		case <-time.After(limit + 4*time.Second):
			return fmt.Errorf("unconfirmed stop")
		}
	})
	output := json.NewEncoder(os.Stdout)
	for {
		var f bridge.Frame
		if err := dec.Decode(&f); err != nil {
			ended <- err
			_ = output.Encode(map[string]any{"lost": h.Label})
			return
		}
		if f.Stream == "exit" {
			tasks.Complete(key)
		}
		_ = output.Encode(map[string]any{"ref": key, "label": h.Label, "frame": f})
		if f.Stream == "exit" {
			if f.Exit == 130 {
				ended <- nil
			} else {
				ended <- errors.New("task completed without cancellation")
			}
			return
		}
	}
}
