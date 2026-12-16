package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/hostproc"
	"gode/internal/kit"
	"gode/internal/lsp"
	"gode/internal/workspace"
)

const outGo = "Go 任务"

type goTask struct {
	debug  *goDebugger
	cancel context.CancelFunc
	mu     sync.Mutex
	output []byte
}

// 只保留等待送到输出面板的最后 64 KiB，避免子进程逐行唤醒窗口。
func (task *goTask) Write(data []byte) (int, error) {
	const limit = 64 << 10
	task.mu.Lock()
	defer task.mu.Unlock()
	n := len(data)
	if n >= limit {
		data = data[n-limit:]
		task.output = task.output[:0]
	}
	if excess := len(task.output) + len(data) - limit; excess > 0 {
		task.output = task.output[:copy(task.output, task.output[excess:])]
	}
	task.output = append(task.output, data...)
	return n, nil
}

func (task *goTask) drain(final bool) string {
	task.mu.Lock()
	defer task.mu.Unlock()
	n := len(task.output)
	if !final {
		for n > 0 && task.output[n-1] != '\n' {
			n--
		}
	}
	if n == 0 {
		return ""
	}
	text := string(task.output[:n])
	task.output = task.output[:copy(task.output, task.output[n:])]
	return strings.ToValidUTF8(text, "�")
}

func (a *App) goLocation() (root, file string) {
	root = a.proj
	if entry := a.activeRepo(); entry != nil {
		root = entry.dir
	}
	if tab := a.ide.cur(); isFileTab(tab) && !tab.diff && !workspace.IsExternalPath(tab.path) {
		file = a.ide.fs.Abs(tab.path)
		if multi, ok := workspace.Unwrap(a.ide.fs).(*workspace.Multi); ok {
			if i, _, found := multi.Split(tab.path); found {
				root = multi.Roots()[i].FS.Abs("")
			}
		}
	}
	return root, file
}

func goEnvironment() []string {
	return slices.DeleteFunc(os.Environ(), func(s string) bool { key, _, _ := strings.Cut(s, "="); return strings.EqualFold(key, "GOROOT") })
}

func (a *App) showGoOutput() {
	a.screen, a.ide.bottomOpen, a.ide.bottomTab = ScreenWork, true, "output"
	a.out.ch, a.out.last = outGo, 0
}

func (a *App) appendGoOutput(text string) {
	if text == "" {
		return
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		a.outAppend(outGo, strings.Clone(strings.TrimSuffix(line, "\r")))
	}
}

func (a *App) stopGoTask() {
	if task := a.goTask; task != nil {
		if task.cancel != nil {
			task.cancel()
		} else {
			a.goTask = nil
			a.outAppend(outGo, "演示任务已停止")
		}
	}
}

func (a *App) startGoTask(action string) {
	a.showGoOutput()
	if a.goTask != nil || action != "build" && action != "test" {
		return
	}
	root, file := a.goLocation()
	if root == "" {
		if a.runDemo {
			a.demoGoTask("success")
		} else {
			a.openAddProject()
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	task := &goTask{cancel: cancel}
	a.goTask = task
	label := "go " + action + " ./..."
	a.outAppend(outGo, label+" · 使用磁盘上的文件")
	a.bg("执行 Go 任务", func() func() {
		defer cancel()
		defer diag.SpanSlow("task", label, 5*time.Second)()
		if file != "" {
			root = lsp.ForFile("main.go").Root(file, root)
		}
		cmd := exec.CommandContext(ctx, "go", action, "./...")
		cmd.Dir, cmd.Env = root, goEnvironment()
		cmd.Stdout, cmd.Stderr = task, task
		cmd.WaitDelay = 2 * time.Second
		hostproc.Group(cmd)
		started := time.Now()
		diag.L("task").Info("启动 Go 任务", "action", action, "dir", root)
		err := cmd.Run()
		elapsed := time.Since(started).Round(time.Millisecond)
		result := "任务完成"
		if ctx.Err() != nil {
			result = "任务已停止"
		} else if err != nil {
			result = "任务失败：" + err.Error()
		}
		diag.L("task").Info("Go 任务结束", "action", action, "code", cmd.ProcessState.ExitCode(), "elapsed", elapsed, "err", err)
		return func() {
			if a.goTask != task {
				return
			}
			a.appendGoOutput(task.drain(true))
			a.outAppend(outGo, fmt.Sprintf("%s · %s", result, elapsed))
			a.goTask = nil
		}
	})
}

func (a *App) goTaskBar(c *ui.Context) {
	if task := a.goTask; task != nil && task.cancel != nil {
		a.appendGoOutput(task.drain(false))
		c.After(150 * time.Millisecond)
	}
	ui.Row(c).PaddingX(8).Height(26).Gap(5).AlignItems(ui.Center).Children(func() {
		if a.goTask == nil {
			kit.Btn(c, "构建", kit.BtnOpt{Small: true}).OnClick(func() { a.startGoTask("build") })
			kit.Btn(c, "测试", kit.BtnOpt{Small: true}).OnClick(func() { a.startGoTask("test") })
			kit.Btn(c, "调试", kit.BtnOpt{Small: true, Tip: a.shortcutTip("调试当前 Go 包", "goDebug")}).OnClick(a.startOrContinueGo)
		} else if a.goTask.debug != nil {
			a.goDebugButtons(c, a.goTask.debug)
		}
		if a.goTask != nil {
			kit.Btn(c, "停止", kit.BtnOpt{Small: true}).OnClick(a.stopGoTask)
		}
	})
}

func (a *App) demoGoTask(state string) {
	if !a.runDemo {
		return
	}
	a.showGoOutput()
	delete(a.out.lines, outGo)
	if state == "empty" {
		return
	}
	a.outAppend(outGo, "演示 · go build ./...")
	switch state {
	case "running":
		a.goTask = &goTask{}
	case "failure":
		a.outAppend(outGo, "main.go:8:2: undefined: route\n任务失败 · 退出码 1")
	case "canceled":
		a.outAppend(outGo, "任务已停止")
	default:
		a.outAppend(outGo, "任务完成 · 1.4s")
	}
}
