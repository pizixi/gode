package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoTaskBuildAndFailure(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "module"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, "module", name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.org/sample\n\ngo 1.24\n")
	write("file.go", "package sample\n")
	a := New(Options{})
	a.SetProject(dir)
	a.ide.openFile("module/file.go", true)
	a.startGoTask("build")
	if a.goTask != nil || !strings.Contains(strings.Join(a.out.lines[outGo], "\n"), "任务完成") {
		t.Fatal(a.out.lines[outGo])
	}
	write("file.go", "package sample\nvar x = missingSymbol\n")
	a.startGoTask("test")
	output := strings.Join(a.out.lines[outGo], "\n")
	if a.goTask != nil || !strings.Contains(output, "任务失败") || !strings.Contains(output, "missingSymbol") {
		t.Fatal(output)
	}
}

func TestGoTaskOutputLimit(t *testing.T) {
	var task goTask
	_, _ = task.Write([]byte(strings.Repeat("abc", 50000) + "\n结尾"))
	if len(task.output) > 64<<10 || !strings.HasSuffix(task.drain(false), "\n") || task.drain(true) != "结尾" {
		t.Fatal("应限制排队数据且保留半行")
	}
}
