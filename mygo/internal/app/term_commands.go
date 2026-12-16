package app

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
	"gode/internal/term"
)

type termCommandNav struct {
	row  int
	y    float32
	used bool
}

var termCommandActions = []struct {
	title  string
	key    ui.Key
	step   int
	failed bool
}{
	{title: "上一条命令", key: ui.KeyUp, step: -1},
	{title: "下一条命令", key: ui.KeyDown, step: 1},
	{title: "最近一次失败", failed: true},
}

func (tp *termPanel) commandSource() *term.Term {
	if tp.t != nil {
		return tp.t
	}
	return tp.reflowDemo
}

func (tp *termPanel) nearbyCommand(step int, failed bool) (term.CmdBlock, bool) {
	screen, source := tp.scr, tp.commandSource()
	if screen == nil || screen.Alt || source == nil {
		return term.CmdBlock{}, false
	}
	base := screen.LineBase
	top := base + max(0, int((tp.scrollY()-padYTerm)/termLineH))
	anchor := top
	if tp.cmdNav.used && tp.cmdNav.y == tp.scrollY() {
		anchor = tp.cmdNav.row
	} else if step < 0 && tp.scrollY() >= tp.st.MaxY-1 {
		anchor = base + screen.LineCount()
	}
	return source.CommandNear(anchor, base, base+screen.LineCount(), step, failed)
}

func (a *App) moveToTerminalCommand(tp *termPanel, step int, failed bool) bool {
	if !a.visibleTerminal(tp) {
		return false
	}
	block, ok := tp.nearbyCommand(step, failed)
	if !ok {
		return false
	}
	row := block.StartRow - 1
	tp.st.Y = clampF(padYTerm+float32(row-tp.scr.LineBase)*termLineH, 0, tp.st.MaxY)
	tp.cmdNav = termCommandNav{row: row, y: tp.scrollY(), used: true}
	tp.focusIt = true
	if failed {
		a.toast = "已定位最近一次失败（退出码 " + itoa(block.Exit) + "）"
	}
	a.redraw()
	return true
}

func (a *App) termCommandMenu(m *ui.Menu, tp *termPanel) {
	if source := tp.commandSource(); source == nil {
		return
	} else if _, _, ok := source.LastCmdDone(); !ok || tp.scr == nil || tp.scr.Alt {
		return
	}
	for _, act := range termCommandActions {
		item := menuItem(m, act.title).Trailing(termCommandKey(act.key))
		_, available := tp.nearbyCommand(act.step, act.failed)
		if item.Disabled(!available).Chosen() {
			a.moveToTerminalCommand(tp, act.step, act.failed)
		}
	}
}

func termCommandKey(key ui.Key) string {
	if key == 0 {
		return ""
	}
	label := "↑"
	if key == ui.KeyDown {
		label = "↓"
	}
	if runtime.GOOS == "darwin" {
		return "⌘" + label
	}
	return "Ctrl+" + label
}

func termCommandDemoOutput() string {
	var out strings.Builder
	for i, cmd := range []string{"go build ./...", "go test ./...", "git status --short"} {
		out.WriteString("$ " + cmd + "\r\n\x1b]133;B\a")
		for j := range 18 {
			out.WriteString("输出 " + itoa(j+1) + " · " + cmd + "\r\n")
		}
		out.WriteString("\x1b]133;C;" + itoa(i%2) + "\a")
	}
	out.WriteString("$ ")
	return out.String()
}
