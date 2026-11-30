package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
)

const (
	rightPanelDefault float32 = 360
	rightPanelMin     float32 = 240
	rightEditorMin    float32 = 300
	rightPanelBlocked         = "请先还原底部面板"
)

type rightViewKind string

const rightViewTerminal rightViewKind = "terminal"

type rightView struct {
	id, icon, title string
	tools, body     func(*ui.Context)
	focus, blur     func()
}

func (a *App) activeRightView() rightView {
	switch a.ide.rightView {
	case rightViewTerminal:
		return a.rightTerminalView()
	default:
		return rightView{id: "empty", icon: "panelR", title: "右侧面板", body: func(c *ui.Context) {
			a.paneActionState(c, "还没有打开视图", "打开终端", a.openRightTerminal)
		}}
	}
}

func (a *App) bottomPanelMaximized() bool { return a.ide.bottomOpen && a.ly.panelMax }

func (a *App) rightPanelShown() bool {
	return a.wsShown() && a.ide.rightOpen && !a.bottomPanelMaximized()
}

func (a *App) rightPanelSize(available float32) (width, limit float32, overlay bool) {
	overlay = available < rightEditorMin+rightPanelMin
	limit = available - rightEditorMin
	if overlay {
		limit = available
	}
	width = clampF(orDef(a.ly.rightPanel, rightPanelDefault), min(rightPanelMin, limit), limit)
	return
}

func (a *App) toggleRightPanel() {
	if a.rightPanelShown() {
		a.hideRightPanel()
		return
	}
	if a.showRightPanel() {
		a.focusRightPanel()
	}
}

func (a *App) showRightPanel() bool {
	if a.bottomPanelMaximized() {
		a.toast = rightPanelBlocked
		a.redraw()
		return false
	}
	if !a.rightPanelShown() {
		log.Info("显示右侧面板")
	}
	a.screen, a.ide.rightOpen = ScreenWork, true
	return true
}

func (a *App) focusRightPanel() {
	if focus := a.activeRightView().focus; focus != nil {
		focus()
	}
	a.redraw()
}

func (a *App) hideRightPanel() {
	a.ide.rightOpen = false
	if blur := a.activeRightView().blur; blur != nil {
		blur()
	}
	if a.ide.cz.zone == zoneRightPanel {
		a.ide.cz.zone = zoneEditor
	}
	log.Info("隐藏右侧面板")
	a.redraw()
}

func (a *App) rightPanel(c *ui.Context) {
	width, limit, overlay := a.rightPanelSize(orDef(a.wsW, a.winW))
	if width <= 0 {
		return
	}
	view := a.activeRightView()
	outer := ui.Column(c.Key("right-pane")).Width(width).MinHeight(0).Shrink(0).Transition(noMotion)
	if overlay {
		outer.Absolute().Top(0).Bottom(0).Right(0).ZIndex(2)
	}
	a.zoneMarkRightPanel(outer)
	outer.Children(func() {
		pane := a.pane(c, overlay).Key("right-pane-chrome").Grow(1).MinHeight(0)
		if overlay && a.tk.Scheme.ID != "b" {
			for _, shadow := range a.tk.Shadow2() {
				pane.Shadow(shadow.X, shadow.Y, shadow.Blur, shadow.Spread, shadow.Color)
			}
		}
		pane.Children(func() {
			a.rightPanelHeader(c, view)
			a.guard(c, view.title, "right-pane:"+view.id, guardCard, func() { view.body(c) })
		})
		a.resizeHandle(c, lyRightPanel, "l", width, rightPanelDefault, min(rightPanelMin, limit), limit, func(value float32) {
			a.ly.rightPanel = value
		})
	})
}

func (a *App) rightPanelHeader(c *ui.Context, view rightView) {
	ui.Row(c).Height(28).Shrink(0).Padding(0, 4, 0, 10).Gap(4).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(a.tk.Bd1).Children(func() {
		kit.Ic(c, view.icon, kit.S12)
		ui.Text(c, view.title).FontWeight(500)
		ui.Spacer(c).Grow(1)
		if view.tools != nil {
			view.tools(c)
		}
		kit.Ib(c.Key("right-pane-hide"), "x", kit.IbOpt{Small: true, Tip: "隐藏右侧面板"}).OnClick(a.hideRightPanel)
	})
}
