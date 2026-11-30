package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
)

const (
	rightPanelDefault float32 = 360
	rightPanelMin     float32 = 240
	rightPanelMax     float32 = 600
	rightEditorMin    float32 = 300
	rightPanelBlocked         = "请先还原底部面板"
)

func (a *App) bottomPanelMaximized() bool { return a.ide.bottomOpen && a.ly.panelMax }

func (a *App) rightPanelShown() bool {
	return a.wsShown() && a.ide.rightOpen && !a.bottomPanelMaximized()
}

func (a *App) rightPanelSize(available float32) (width, limit float32, overlay bool) {
	overlay = available < rightEditorMin+rightPanelMin
	limit = min(rightPanelMax, available-rightEditorMin)
	if overlay {
		limit = available
	}
	width = clampF(orDef(a.ly.rightPanel, rightPanelDefault), min(rightPanelMin, limit), limit)
	return
}

func (a *App) toggleRightPanel() {
	if a.bottomPanelMaximized() {
		a.toast = rightPanelBlocked
		a.redraw()
		return
	}
	if a.rightPanelShown() {
		a.hideRightPanel()
		return
	}
	a.screen, a.ide.rightOpen = ScreenWork, true
	if a.ide.rightTerm == nil {
		a.startRightTerminal()
	}
	if tp := a.ide.rightTerm; tp != nil {
		tp.focusIt = true
	}
	log.Info("显示右侧面板")
	a.redraw()
}

func (a *App) hideRightPanel() {
	a.ide.rightOpen = false
	if tp := a.ide.rightTerm; tp != nil {
		tp.cancelSelection()
		tp.pend, tp.compose, tp.preedit = ui.KeyUnknown, false, ""
		tp.focusIt, tp.find.focus = false, false
		if a.termPasteReq == tp {
			a.termPasteReq = nil
		}
	}
	if a.ide.cz.zone == zoneRightPanel {
		a.ide.cz.zone = zoneEditor
	}
	log.Info("隐藏右侧面板")
	a.redraw()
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

func (a *App) rightPanel(c *ui.Context) {
	width, limit, overlay := a.rightPanelSize(orDef(a.wsW, a.winW))
	if width <= 0 {
		return
	}
	outer := ui.Column(c.Key("right-pane")).Width(width).MinHeight(0).Shrink(0).Transition(noMotion)
	if overlay {
		outer.Absolute().Top(0).Bottom(0).Right(0).ZIndex(2)
	}
	a.zoneMarkRightPanel(outer)
	outer.Children(func() {
		pane := a.pane(c, overlay).Key("right-terminal-pane").Grow(1).MinHeight(0)
		if overlay && a.tk.Scheme.ID != "b" {
			for _, shadow := range a.tk.Shadow2() {
				pane.Shadow(shadow.X, shadow.Y, shadow.Blur, shadow.Spread, shadow.Color)
			}
		}
		pane.Children(func() {
			a.rightPanelHeader(c, a.ide.rightTerm)
			a.guard(c, "右侧终端", "right-terminal", guardCard, func() { a.rightPanelBody(c) })
		})
		a.resizeHandle(c, lyRightPanel, "l", width, rightPanelDefault, min(rightPanelMin, limit), limit, func(value float32) {
			a.ly.rightPanel = value
		})
	})
}

func (a *App) rightPanelHeader(c *ui.Context, tp *termPanel) {
	ui.Row(c).Height(28).Shrink(0).Padding(0, 4, 0, 10).Gap(4).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(a.tk.Bd1).Children(func() {
		kit.Ic(c, "terminal", kit.S12)
		ui.Text(c, "终端").FontWeight(500)
		ui.Spacer(c).Grow(1)
		if tp != nil && (tp.t != nil || tp.err != "" || tp.preview == "grid" || tp.preview == "error") {
			kit.Ib(c.Key("right-term-end"), "trash", kit.IbOpt{Small: true, Tip: "结束右侧终端"}).OnClick(func() {
				a.confirmEndTerminal(tp, func() { a.endRightTerminal(tp) })
			})
		}
		kit.Ib(c.Key("right-pane-hide"), "x", kit.IbOpt{Small: true, Tip: "隐藏右侧面板"}).OnClick(a.hideRightPanel)
	})
}

func (a *App) rightPanelBody(c *ui.Context) {
	tp := a.ide.rightTerm
	if tp != nil && a.termPreview(c, tp) {
		return
	}
	switch {
	case a.proj == "" && !a.runDemo:
		a.termLaunchState(c, "打开项目文件夹后可启动终端", "打开文件夹…", a.openAddProject)
	case tp == nil:
		a.termLaunchState(c, "右侧没有运行的终端", "启动终端", a.startRightTerminal)
	default:
		a.realTerminal(c, tp, "right-termbody")
	}
}

func (a *App) demoRightPanel(mode string) {
	a.screen, a.ide.rightOpen = ScreenWork, true
	a.endRightTerminal(a.ide.rightTerm)
	switch mode {
	case "live":
		a.startRightTerminal()
	case "empty":
	case "loading", "error", "no-project":
		a.ide.rightTerm = &termPanel{preview: mode}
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
