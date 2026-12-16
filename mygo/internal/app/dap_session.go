package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gode/internal/diag"
	"gode/internal/hostproc"
	"gode/internal/lsp"
)

type debugFrame struct {
	Name   string
	Line   int
	Source struct{ Path string }
}

type debugPacket struct {
	Type, Event, Command, Message string
	Success                       bool
	Body                          struct {
		ThreadID, ExitCode          int
		Output, Reason, Description string
		StackFrames                 []debugFrame
		Breakpoints                 []struct {
			Verified bool
			Message  string
		}
		Error *struct{ Format string }
	}
}

type debugControl struct {
	command, file string
	lines         []int
}

type debugEvent struct {
	paused bool
	frame  debugFrame
	reason string
}

const pDelvePath = "debug.delvePath"

var errDelveVersion = errors.New("Delve 与当前 Go 版本不兼容，请在设置 → 语言服务 → Go 调试中指定匹配的 Delve")

// Delve 主动连接随机分配的回环端口。协议读写、构建和等待进程都在后台完成。
func runDelve(ctx context.Context, executable, dir string, points map[string][]int, controls <-chan debugControl, output *goTask, notify func(debugEvent)) error {
	defer diag.SpanSlow("dap", "Go 调试会话", 30*time.Minute)()
	if executable == "" {
		executable = "dlv"
	} else if !filepath.IsAbs(executable) {
		return errors.New("请在设置中填写 Delve 的完整路径")
	}
	bin, err := exec.LookPath(executable)
	if err != nil {
		return errors.New("找不到 dlv，请安装 Delve 或在设置 → 语言服务 → Go 调试中指定路径")
	}
	tmp, err := os.MkdirTemp("", "gode-debug-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	program := filepath.Join(tmp, "debug.exe")
	defer os.Remove(program)
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return err
	}
	defer listener.Close()
	_ = listener.SetDeadline(time.Now().Add(10 * time.Second))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopAccept := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stopAccept()
	cmd := exec.CommandContext(ctx, bin, "dap", "--client-addr="+listener.Addr().String())
	cmd.Env, cmd.Dir = goEnvironment(), dir
	cmd.Stdout, cmd.Stderr = output, output
	cmd.WaitDelay = 2 * time.Second
	hostproc.Group(cmd)
	start := time.Now()
	if err = cmd.Start(); err != nil {
		return err
	}
	diag.L("dap").Info("启动 Delve", "pid", cmd.Process.Pid)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer listener.Close()
		defer diag.Recover("dap.wait")
		waitErr := cmd.Wait()
		diag.L("dap").Info("Delve 已退出", "code", cmd.ProcessState.ExitCode(), "elapsed", time.Since(start), "err", waitErr)
	}()
	defer func() {
		cancel()
		<-finished
	}()
	conn, err := listener.AcceptTCP()
	if err != nil {
		return fmt.Errorf("连接 Delve 失败：%w", err)
	}
	_ = listener.Close()
	defer conn.Close()
	err = serveDebugSession(ctx, conn, dir, program, points, controls, output, notify)
	if err == nil {
		select {
		case <-finished:
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
	return err
}

func serveDebugSession(ctx context.Context, conn net.Conn, dir, program string, points map[string][]int, controls <-chan debugControl, output *goTask, notify func(debugEvent)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	packets := make(chan debugPacket)
	readErr := make(chan error, 1)
	go func() {
		defer diag.Recover("dap.read")
		reader := bufio.NewReader(conn)
		for {
			data, err := lsp.ReadFrame(reader)
			var packet debugPacket
			if err == nil {
				err = json.Unmarshal(data, &packet)
			}
			if err != nil {
				readErr <- err
				return
			}
			select {
			case packets <- packet:
			case <-ctx.Done():
				return
			}
		}
	}()
	seq := 0
	send := func(command string, args any) error {
		seq++
		data, err := json.Marshal(map[string]any{"seq": seq, "type": "request", "command": command, "arguments": args})
		if err != nil {
			return err
		}
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return lsp.WriteFrame(conn, data)
	}
	setPoints := func(path string, lines []int) error {
		bp := make([]map[string]int, 0, len(lines))
		for _, line := range lines {
			bp = append(bp, map[string]int{"line": line})
		}
		return send("setBreakpoints", map[string]any{"source": map[string]string{"path": path}, "breakpoints": bp})
	}
	if err := send("initialize", map[string]any{"clientID": "gode", "adapterID": "go", "linesStartAt1": true, "columnsStartAt1": true, "pathFormat": "path"}); err != nil {
		return err
	}
	startup := time.NewTimer(90 * time.Second)
	defer startup.Stop()
	thread, configuring := 1, 0
	var reason string
	for {
		var err error
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-startup.C:
			return errors.New("Delve 启动超时")
		case err := <-readErr:
			return fmt.Errorf("调试连接中断：%w", err)
		case control := <-controls:
			switch control.command {
			case "setBreakpoints":
				err = setPoints(control.file, control.lines)
			case "next", "continue", "stepIn", "stepOut", "pause":
				err = send(control.command, map[string]int{"threadId": thread})
			}
		case packet := <-packets:
			body := packet.Body
			if packet.Type == "response" && !packet.Success {
				msg := packet.Message
				if body.Error != nil {
					msg = body.Error.Format
				}
				if strings.Contains(msg, "Version of Delve is too old") || strings.Contains(msg, "Go version") && strings.Contains(msg, "too old for this version of Delve") {
					return errDelveVersion
				}
				return fmt.Errorf("%s 失败：%s", packet.Command, msg)
			}
			switch packet.Command {
			case "initialize":
				err = send("launch", map[string]any{"mode": "debug", "program": dir, "cwd": dir, "output": program, "stopOnEntry": len(points) == 0, "outputMode": "remote"})
			case "setBreakpoints":
				for _, bp := range body.Breakpoints {
					if !bp.Verified {
						fmt.Fprintln(output, "断点未生效："+bp.Message)
					}
				}
				if configuring > 0 {
					configuring--
					if configuring == 0 {
						err = send("configurationDone", struct{}{})
					}
				}
			case "configurationDone":
				startup.Stop()
				notify(debugEvent{})
			case "stackTrace":
				event := debugEvent{paused: true, reason: reason}
				if len(body.StackFrames) > 0 {
					event.frame = body.StackFrames[0]
				}
				for _, frame := range body.StackFrames {
					fmt.Fprintf(output, "%s · %s:%d\n", frame.Name, frame.Source.Path, frame.Line)
				}
				notify(event)
			}
			switch packet.Event {
			case "initialized":
				configuring = len(points)
				for file, lines := range points {
					slices.Sort(lines)
					if err = setPoints(file, lines); err != nil {
						return err
					}
				}
				if configuring == 0 {
					err = send("configurationDone", struct{}{})
				}
			case "output":
				_, _ = output.Write([]byte(body.Output))
			case "stopped":
				if body.ThreadID > 0 {
					thread = body.ThreadID
				}
				reason = strings.TrimSpace(body.Reason + " " + body.Description)
				err = send("stackTrace", map[string]int{"threadId": thread, "levels": 12})
			case "continued":
				notify(debugEvent{})
			case "exited":
				fmt.Fprintf(output, "程序退出码 %d\n", body.ExitCode)
			case "terminated":
				_ = send("disconnect", map[string]bool{"terminateDebuggee": true})
				return nil
			}
		}
		if err != nil {
			return err
		}
	}
}
