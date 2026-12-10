package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

func (a *App) openRightTerminal() {
	if a.showRightPanel() {
		a.setRightView(rightViewTerminal)
		if a.ide.rightTerm == nil {
			a.startRightTerminal()
		}
		a.focusRightPanel()
	}
}

func (a *App) rightTerminalAvailable() bool {
	return !a.ide.rightTermNoProject && (a.proj != "" || a.runDemo && a.hasEditorProject())
}

func (a *App) startRightTerminal() {
	if !a.rightTerminalAvailable() || !a.showRightPanel() {
		return
	}
	tp := &termPanel{}
	if a.proj == "" {
		tp.preview = "grid"
	}
	a.setRightView(rightViewTerminal)
	a.addRightTerminal(tp)
	log.Info("新建右侧终端", "会话", tp.rightID, "演示", tp.preview != "")
}

func (a *App) addRightTerminal(tp *termPanel) {
	a.ide.rightTermSeq++
	tp.rightID = a.ide.rightTermSeq
	a.ide.rightTerms = append(a.ide.rightTerms, tp)
	a.activateRightTerminal(tp)
}

func (a *App) activateRightTerminal(tp *termPanel) {
	if tp != a.ide.rightTerm {
		a.blurRightTerminal(a.ide.rightTerm)
		a.ide.rightTerm = tp
	}
	if tp != nil {
		tp.focusIt = true
	}
	a.redraw()
}

func (a *App) selectRightTerminal(tp *termPanel) {
	if !a.rightPanelShown() || !slices.Contains(a.ide.rightTerms, tp) {
		return
	}
	if a.ide.rightTerm != tp {
		log.Info("切换右侧终端", "会话", tp.rightID)
	}
	a.activateRightTerminal(tp)
}

func (a *App) blurRightTerminal(tp *termPanel) {
	if tp == nil {
		return
	}
	tp.cancelSelection()
	tp.pend, tp.compose, tp.preedit = ui.KeyUnknown, false, ""
	tp.focusIt, tp.find.focus = false, false
	tp.link, tp.hoverOn = nil, false
	if a.termFocus == tp {
		a.termFocus = nil
	}
	if a.termFocusWithin == tp {
		a.termFocusWithin = nil
	}
	if a.termPasteReq == tp {
		a.termPasteReq = nil
	}
	if edit := a.ide.rightTermRename; edit != nil && edit.term == tp {
		a.ide.rightTermRename = nil
	}
}

func (a *App) askEndRightTerminal(tp *termPanel) {
	if tp != nil && slices.Contains(a.ide.rightTerms, tp) {
		a.confirmEndTerminal(tp, func() { a.endRightTerminal(tp) })
	}
}

func (a *App) endRightTerminal(tp *termPanel) {
	index := slices.Index(a.ide.rightTerms, tp)
	if index < 0 {
		return
	}
	a.ide.rightTerms = slices.Delete(a.ide.rightTerms, index, index+1)
	if a.ide.rightTerm == tp {
		var next *termPanel
		if remaining := len(a.ide.rightTerms); remaining != 0 {
			next = a.ide.rightTerms[min(index, remaining-1)]
		} else {
			a.ide.rightTermMenu = false
		}
		a.activateRightTerminal(next)
	}
	a.detachTerm(tp)
	log.Info("结束右侧终端", "会话", tp.rightID, "剩余", len(a.ide.rightTerms))
	a.redraw()
}

func (a *App) closeRightTerminals() {
	a.blurRightTerminal(a.ide.rightTerm)
	for _, tp := range a.ide.rightTerms {
		a.detachTerm(tp)
	}
	a.ide.rightTerms, a.ide.rightTerm, a.ide.rightTermRename = nil, nil, nil
	a.ide.rightTermMenu, a.ide.rightTermNoProject = false, false
}

func (a *App) rightTerminalView() rightView {
	view := rightView{id: string(rightViewTerminal), icon: "terminal", title: "终端", body: a.rightTerminalBody, tools: a.rightTerminalTools}
	if tp := a.ide.rightTerm; tp != nil {
		view.tabs = a.rightTerminalTabs
		view.focus = func() { tp.focusIt = true }
		view.blur = func() {
			a.ide.rightTermMenu = false
			a.blurRightTerminal(tp)
		}
	}
	return view
}

func (a *App) rightTerminalBody(c *ui.Context) {
	tp := a.ide.rightTerm
	if tp == nil {
		a.rightPanelEmptyState(c, "右侧没有运行的终端")
		return
	}
	ui.Column(c.Key("right-session-" + itoa(tp.rightID))).Grow(1).MinHeight(0).MinWidth(0).Children(func() {
		if !a.termPreview(c, tp) {
			a.realTerminal(c, tp, "right-termbody")
		}
	})
}

func (a *App) demoRightPanel(mode string) {
	if mode == "files" {
		a.openRightFiles()
		return
	}
	a.screen, a.ide.rightOpen = ScreenWork, true
	a.closeRightTerminals()
	a.ide.rightView = rightViewTerminal
	switch mode {
	case "panel":
		a.ide.rightView = ""
	case "live":
		a.startRightTerminal()
	case "empty":
	case "no-project":
		a.ide.rightTermNoProject = true
	case "loading", "error", "reflow", "commands":
		a.addRightTerminal(&termPanel{preview: mode})
	case "tabs", "menu", "rename":
		a.addRightTerminal(&termPanel{preview: "grid"})
		a.addRightTerminal(&termPanel{preview: "reflow", demoTitle: "构建 · router-demo"})
		a.addRightTerminal(&termPanel{preview: "grid", label: "日志 · router-demo"})
		a.activateRightTerminal(a.ide.rightTerms[0])
		a.ide.rightTermMenu = mode == "menu"
		if mode == "rename" {
			a.beginRightTermRename(a.ide.rightTerm)
		}
	default:
		tp := &termPanel{preview: "grid"}
		a.addRightTerminal(tp)
		if mode == "find" {
			a.openTerminalFind(tp)
			tp.find.query = "ABC"
		}
		if mode == "confirm" {
			a.confirmEndRunningTerminal(func() { a.endRightTerminal(tp) })
		}
	}
}
