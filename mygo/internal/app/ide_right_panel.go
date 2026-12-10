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

const (
	rightViewTerminal rightViewKind = "terminal"
	rightViewFiles    rightViewKind = "files"
)

type rightView struct {
	id, icon, title   string
	tabs, tools, body func(*ui.Context)
	focus, blur       func()
}

func (a *App) activeRightView() rightView {
	switch a.ide.rightView {
	case rightViewTerminal:
		return a.rightTerminalView()
	case rightViewFiles:
		return rightView{id: string(rightViewFiles), icon: "folder", title: "文件树", body: a.rightFileTree, tools: func(c *ui.Context) {
			kit.Ib(c.Key("right-open-term"), "terminal", kit.IbOpt{Small: true, Tip: "在右侧打开终端"}).Shrink(0).OnClick(a.openRightTerminal)
		}, focus: func() {
			if a.hasEditorProject() && !a.fo.active() {
				a.ide.treeMore.Focus()
			}
		}, blur: func() {
			a.ide.treeMore.CancelFocus()
			a.filesFocus = false
		}}
	default:
		return rightView{id: "empty", icon: "panelR", title: "右侧面板", tools: a.rightTerminalNewButton, body: func(c *ui.Context) {
			a.rightPanelEmptyState(c, "还没有打开视图")
		}}
	}
}

func (a *App) setRightView(kind rightViewKind) {
	if a.ide.rightView != kind {
		if blur := a.activeRightView().blur; blur != nil {
			blur()
		}
		a.ide.rightView = kind
	}
}

func (a *App) openRightFiles() {
	if a.showRightPanel() {
		a.setRightView(rightViewFiles)
		log.Info("在右侧显示文件树")
		a.focusRightPanel()
	}
}

func (a *App) rightFilesShown() bool {
	return a.ide.rightView == rightViewFiles && a.rightPanelShown()
}

func (a *App) rightFileTree(c *ui.Context) {
	if !a.hasEditorProject() {
		a.paneActionState(c, "打开项目文件夹后可浏览文件", "打开文件夹…", a.openAddProject)
		return
	}
	a.autoReveal()
	ui.Column(c.Key("right-files")).Grow(1).MinHeight(0).PaddingX(sideContentInset).Children(func() { a.projectTree(c) })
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
	ui.Row(c.Key("right-pane-head")).Height(28).Shrink(0).PaddingX(6).Gap(2).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(a.tk.Bd1).Children(func() {
		ui.Row(c).Height(28).Shrink(0).PaddingX(7).Gap(5).AlignItems(ui.Center).Children(func() {
			kit.Ic(c, view.icon, kit.S12)
			ui.Text(c, view.title).FontWeight(500).SingleLine()
			if view.id != "empty" {
				ui.Box(c).Absolute().Left(7).Right(7).Bottom(0).Height(2).Radius(2).Background(a.tk.Ac)
			}
		})
		if view.tabs != nil {
			view.tabs(c)
		} else {
			ui.Spacer(c).Grow(1)
		}
		if view.id != string(rightViewFiles) {
			kit.Ib(c.Key("right-open-files"), "folder", kit.IbOpt{Small: true, Tip: "在右侧显示文件树"}).Shrink(0).OnClick(a.openRightFiles)
		}
		if view.tools != nil {
			view.tools(c)
		}
		kit.Ib(c.Key("right-pane-hide"), "x", kit.IbOpt{Small: true, Tip: "隐藏右侧面板"}).Shrink(0).OnClick(a.hideRightPanel)
	})
}

func (a *App) rightPanelEmptyState(c *ui.Context, message string) {
	if !a.rightTerminalAvailable() {
		a.paneActionState(c, "打开项目文件夹后可启动终端", "打开文件夹…", a.openAddProject)
		return
	}
	ui.Text(c, message).Margin(6, 10, 6, 10).TextColor(a.tk.Tx2)
}
