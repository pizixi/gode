package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
)

func (a *App) openRightTerminal() {
	if a.showRightPanel() {
		a.ide.rightView = rightViewTerminal
		a.startRightTerminal()
		a.focusRightPanel()
	}
}

func (a *App) startRightTerminal() {
	if a.ide.rightTerm != nil || (a.proj == "" && !a.runDemo) {
		return
	}
	tp := &termPanel{focusIt: true}
	if a.proj == "" {
		tp.preview = "grid"
	}
	a.ide.rightTerm = tp
	log.Info("打开右侧终端", "演示", tp.preview != "")
	a.redraw()
}

func (a *App) endRightTerminal(tp *termPanel) {
	if tp == nil || a.ide.rightTerm != tp {
		return
	}
	a.ide.rightTerm = nil
	a.detachTerm(tp)
	log.Info("结束右侧终端")
	a.redraw()
}

func (a *App) rightTerminalView() rightView {
	view := rightView{id: string(rightViewTerminal), icon: "terminal", title: "终端", body: a.rightTerminalBody}
	if tp := a.ide.rightTerm; tp != nil {
		view.focus = func() { tp.focusIt = true }
		view.blur = func() {
			tp.cancelSelection()
			tp.pend, tp.compose, tp.preedit = ui.KeyUnknown, false, ""
			tp.focusIt, tp.find.focus = false, false
			if a.termPasteReq == tp {
				a.termPasteReq = nil
			}
		}
		if tp.t != nil || tp.err != "" || tp.preview == "grid" || tp.preview == "error" || tp.preview == "reflow" {
			view.tools = func(c *ui.Context) {
				kit.Ib(c.Key("right-term-end"), "trash", kit.IbOpt{Small: true, Tip: "结束右侧终端"}).OnClick(func() {
					a.confirmEndTerminal(tp, func() { a.endRightTerminal(tp) })
				})
			}
		}
	}
	return view
}

func (a *App) rightTerminalBody(c *ui.Context) {
	tp := a.ide.rightTerm
	if tp != nil && a.termPreview(c, tp) {
		return
	}
	switch {
	case a.proj == "" && !a.runDemo:
		a.paneActionState(c, "打开项目文件夹后可启动终端", "打开文件夹…", a.openAddProject)
	case tp == nil:
		a.paneActionState(c, "右侧没有运行的终端", "启动终端", a.startRightTerminal)
	default:
		a.realTerminal(c, tp, "right-termbody")
	}
}

func (a *App) demoRightPanel(mode string) {
	a.screen, a.ide.rightOpen = ScreenWork, true
	a.endRightTerminal(a.ide.rightTerm)
	a.ide.rightView = rightViewTerminal
	switch mode {
	case "panel":
		a.ide.rightView = ""
	case "live":
		a.startRightTerminal()
	case "empty":
	case "loading", "error", "no-project", "reflow":
		a.ide.rightTerm = &termPanel{preview: mode, focusIt: mode == "reflow"}
	default:
		tp := &termPanel{preview: "grid", focusIt: true}
		a.ide.rightTerm = tp
		if mode == "find" {
			a.openTerminalFind(tp)
			tp.find.query = "ABC"
		}
		if mode == "confirm" {
			a.confirmEndRunningTerminal(func() { a.endRightTerminal(tp) })
		}
	}
}
