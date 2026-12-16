package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/workspace"
)

type goDebugger struct {
	controls      chan debugControl
	ready, paused bool
	path          string
	line          int
}

func debugSource(tab *ideTab) bool {
	return isFileTab(tab) && tab.buf != nil && tab.st != nil && !tab.diff && !workspace.IsExternalPath(tab.path) && strings.HasSuffix(tab.path, ".go")
}

func (a *App) toggleGoBreakpoint() {
	tab := a.ide.cur()
	if !debugSource(tab) {
		a.toast = "请先打开项目内的 Go 文件"
		return
	}
	line := tab.st.CursorPos().Line + 1
	if a.breakpoints == nil {
		a.breakpoints = make(map[string][]int)
	}
	lines := slices.Clone(a.breakpoints[tab.path])
	index, found := slices.BinarySearch(lines, line)
	if found {
		lines = slices.Delete(lines, index, index+1)
	} else {
		lines = slices.Insert(lines, index, line)
	}
	if task := a.goTask; task != nil && task.debug != nil && task.cancel != nil {
		if !task.debug.ready {
			a.toast = "调试器正在启动，请稍后重试"
			return
		}
		select {
		case task.debug.controls <- debugControl{command: "setBreakpoints", file: a.ide.fs.Abs(tab.path), lines: lines}:
		default:
			a.toast = "调试器忙，请稍后重试"
			return
		}
	}
	if len(lines) == 0 {
		delete(a.breakpoints, tab.path)
	} else {
		a.breakpoints[tab.path] = lines
	}
	diag.L("dap").Info("切换行断点", "line", line, "enabled", !found)
}

func (a *App) breakpointGutter(c *ui.Context, tab *ideTab) {
	lines := a.breakpoints[tab.path]
	if len(lines) == 0 {
		return
	}
	first, last := tab.st.VisibleLines()
	for _, line := range lines {
		if line-1 < first || line-1 > last || line > tab.buf.LineCount() {
			continue
		}
		top := float32(tab.st.LineTop(line-1) - tab.st.ScrollY())
		ui.Box(c).Key("bp-"+itoa(line)).Absolute().Left(scopeBarX(tab, a)+6).Top(top+(edLineH*edScale-8)/2).Size(8, 8).Radius(4).Background(a.tk.Err).PassThrough()
	}
}

func (a *App) startOrContinueGo() {
	if a.goTask != nil {
		a.showGoOutput()
		if a.goTask.debug != nil && a.goTask.debug.paused {
			a.debugCommand("continue")
		}
		return
	}
	if a.runDemo && a.proj == "" {
		a.demoGoDebug("paused")
		return
	}
	tab := a.ide.cur()
	if !debugSource(tab) || a.proj == "" {
		a.toast = "请先打开 Go 可执行包的源文件"
		return
	}
	if tab.dirty() || a.ide.textSaves[tab.path] != nil {
		a.toast = "请先保存当前文件再调试"
		return
	}
	root, file := a.goLocation()
	points := make(map[string][]int)
	for name, lines := range a.breakpoints {
		abs := a.ide.fs.Abs(name)
		if _, local := relUnder(root, abs); local {
			points[abs] = slices.Clone(lines)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	dbg := &goDebugger{controls: make(chan debugControl, 8)}
	task := &goTask{cancel: cancel, debug: dbg}
	a.goTask = task
	a.showGoOutput()
	a.outAppend(outGo, "正在启动 Delve · "+tab.path)
	executable := strings.TrimSpace(a.prefs.Str(pDelvePath, ""))
	a.bg("调试 Go 包", func() func() {
		defer cancel()
		err := runDelve(ctx, executable, filepath.Dir(file), points, dbg.controls, task, func(event debugEvent) {
			a.onUI(func() {
				if a.goTask != task {
					return
				}
				dbg.ready, dbg.paused = true, event.paused
				if !event.paused {
					return
				}
				a.appendGoOutput(task.drain(true))
				a.outAppend(outGo, "已暂停 · "+event.reason)
				path, local := a.lspPaths().resolve(event.frame.Source.Path)
				dbg.path, dbg.line = "", 0
				if local && event.frame.Line > 0 {
					dbg.path, dbg.line = a.ide.filePath(path), event.frame.Line-1
					a.jumpTo(dbg.path, dbg.line, 0, 0)
				}
			})
		})
		result := "调试结束"
		if ctx.Err() != nil {
			result = "调试已停止"
		} else if err != nil {
			result = "调试失败：" + err.Error()
			diag.L("dap").Warn("调试会话失败", "err", err)
		}
		return func() {
			if a.goTask != task {
				return
			}
			a.appendGoOutput(task.drain(true))
			a.outAppend(outGo, result)
			a.goTask = nil
		}
	})
}

func (a *App) debugCommand(command string) {
	task := a.goTask
	if task == nil || task.debug == nil {
		return
	}
	dbg := task.debug
	if task.cancel == nil {
		dbg.paused = command != "continue"
		if !dbg.paused {
			a.demoGoDebug("done")
		}
		return
	}
	if !dbg.ready || (command == "pause") == dbg.paused {
		return
	}
	select {
	case dbg.controls <- debugControl{command: command}:
		dbg.paused = false
		diag.L("dap").Info("调试操作", "command", command)
	default:
		a.toast = "调试器忙，请稍后重试"
	}
}

func (a *App) goDebugButtons(c *ui.Context, dbg *goDebugger) {
	if !dbg.ready {
		ui.Text(c, "启动中…")
		return
	}
	if !dbg.paused {
		kit.Btn(c, "暂停", kit.BtnOpt{Small: true}).OnClick(func() { a.debugCommand("pause") })
		return
	}
	for _, action := range []struct{ name, command string }{{"继续", "continue"}, {"单步", "next"}, {"进入", "stepIn"}, {"跳出", "stepOut"}} {
		kit.Btn(c, action.name, kit.BtnOpt{Small: true}).OnClick(func() { a.debugCommand(action.command) })
	}
}

func (a *App) demoGoDebug(mode string) {
	a.showGoOutput()
	a.goTask = nil
	delete(a.out.lines, outGo)
	switch mode {
	case "error":
		a.outAppend(outGo, "演示 · 找不到 dlv，请安装 Delve 后重试")
	case "done":
		a.outAppend(outGo, "演示 · 调试结束")
	default:
		a.ide.openFile("src/router.rs", true)
		tab := a.ide.cur()
		a.breakpoints = map[string][]int{tab.path: {17}}
		a.goTask = &goTask{debug: &goDebugger{ready: true, paused: mode == "paused", path: tab.path, line: 16}}
		a.outAppend(outGo, "演示 · 已连接调试器")
		if mode == "paused" {
			a.outAppend(outGo, "演示 · 断点 · src/router.rs:17")
		}
	}
}
