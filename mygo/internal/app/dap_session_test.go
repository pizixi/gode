package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestGoDebugBreakpointAndStep(t *testing.T) {
	executable, err := exec.LookPath("dlv")
	if err != nil {
		t.Skip("需要本机安装 Delve")
	}
	dir := t.TempDir()
	name := filepath.Join(dir, "main.go")
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/debugsession\n\ngo 1.24\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("package main\nfunc main(){\n n:=1\n n++\n println(n)\n}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Second)
	defer cancel()
	commands := make(chan debugControl, 4)
	var stopped []int
	var output goTask
	err = runDelve(ctx, executable, dir, map[string][]int{name: {3}}, commands, &output, func(ev debugEvent) {
		if ev.paused {
			stopped = append(stopped, ev.frame.Line)
			command := "continue"
			if len(stopped) == 1 {
				command = "next"
			}
			commands <- debugControl{command: command}
		}
	})
	if errors.Is(err, errDelveVersion) {
		t.Skip(err)
	}
	if err != nil || len(stopped) != 2 || stopped[0] != 3 || stopped[1] != 4 {
		t.Fatalf("调试失败 %v，停靠行 %v，输出 %s", err, stopped, output.drain(true))
	}
}
