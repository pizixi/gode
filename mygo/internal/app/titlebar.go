package app

import (
	"runtime"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

func (a *App) titlebar(c *ui.Context) {
	if runtime.GOOS == "windows" {
		a.windowsTitlebar(c)
		return
	}
	t := a.tk
	bar := c.TitleBar()
	row := ui.Row(c).Height(theme.HBar).PaddingX(10).Gap(8).Shrink(0).AlignItems(ui.Center).DragWindow()
	if t.Scheme.ID != "b" {
		row.BorderWidth(0, 0, 1, 0).BorderColor(t.Bd2)
	}
	row.Children(func() {
		a.lights(c, bar.Left)
		a.titleNav(c, false)
		if a.winW >= 640 {
			a.titleHistory(c)
		}
		a.crumb(c)
		ui.Spacer(c).Grow(1)
		if a.compactTitle() {
			a.titleSearch(c, false)
		} else {
			a.cmdk(c)
		}
		a.titleTools(c, false)
	})
}

func titleKey(mac, win string) string {
	if runtime.GOOS == "windows" {
		return win
	}
	return mac
}

func (a *App) titleNav(c *ui.Context, small bool) {
	tip := "导航栏 " + titleKey("⌘B", "Ctrl+B")
	if a.useSideDrawer() {
		tip = "导航抽屉 " + titleKey("⌘B", "Ctrl+B")
	}
	kit.Ib(c, "panelL", kit.IbOpt{Tip: tip, On: a.sideOpen, Toggle: true, Small: small}).OnClick(func() { a.sideOpen = !a.sideOpen })
}

func (a *App) titleHistory(c *ui.Context) {
	dim := func(enabled bool) ui.Color {
		if enabled {
			return a.tk.Tx2
		}
		return a.tk.Tx4
	}
	kit.Ib(c, "arrowL", kit.IbOpt{Tip: "后退 " + titleKey("⌃-", "Ctrl+-"), Color: dim(a.ide.canBack())}).OnClick(func() { a.navGo(-1) })
	kit.Ib(c, "arrow", kit.IbOpt{Tip: "前进 " + titleKey("⌃⇧-", "Ctrl+Shift+-"), Color: dim(a.ide.canForward())}).OnClick(func() { a.navGo(1) })
}

func (a *App) titleSearch(c *ui.Context, small bool) {
	kit.Ib(c, "search", kit.IbOpt{Tip: "命令面板 " + titleKey("⌘K", "Ctrl+K"), Small: small}).OnClick(a.openPalette)
}

func (a *App) titleTools(c *ui.Context, small bool) {
	lay := kit.Ib(c, "layout", kit.IbOpt{Tip: "布局:" + a.tk.Scheme.Name, On: a.popup == "layout", Toggle: true, Small: small})
	lay.OnClick(func() { a.togglePop("layout") })
	a.layoutPopup(c, lay)
	kit.Ib(c, "panelB", kit.IbOpt{Tip: "底部面板 " + titleKey("⌘J", "Ctrl+J"), On: a.screen == ScreenWork && a.ide.bottomOpen, Toggle: true, Small: small}).OnClick(func() {
		if a.screen != ScreenWork {
			a.screen, a.ide.bottomOpen = ScreenWork, true
			return
		}
		a.ide.bottomOpen = !a.ide.bottomOpen
	})
	rightTip := "右侧面板 " + a.shortcutDisplay("rightPanel")
	blocked := a.bottomPanelMaximized()
	if blocked {
		rightTip = rightPanelBlocked
	}
	kit.Ib(c.Key("title-right-pane"), "panelR", kit.IbOpt{Tip: rightTip, On: a.rightPanelShown(), Toggle: true, Small: small, Disabled: blocked}).OnClick(a.toggleRightPanel)
	bell := a.noticeBell(c, small)
	a.noticePanel(c, bell)
	kit.Ib(c, "gear", kit.IbOpt{Tip: "设置", Small: small, On: a.screen == ScreenSettings}).OnClick(func() {
		if a.screen == ScreenSettings {
			a.closeSettings()
		} else {
			a.openSettings(a.setTab)
		}
	})
}

func (a *App) lights(c *ui.Context, room float32) {
	if room > 0 {
		ui.Box(c).Width(max(0, room-10)).Height(1).Shrink(0)
		return
	}
	if a.fakeLights {
		ui.Row(c).Gap(7).Padding(0, 6, 0, 2).Shrink(0).Children(func() {
			for _, color := range []string{"#FF5F57", "#FEBC2E", "#28C840"} {
				ui.Box(c).Size(11.5, 11.5).Radius(6).Background(ui.Hex(color))
			}
		})
	}
}

func (a *App) crumb(c *ui.Context) {
	ui.Row(c).Gap(5).PaddingStart(4).MinWidth(0).Clip().TextColor(a.tk.Tx3).Children(func() {
		kit.Ic(c, "folder", kit.S12)
		ui.Text(c, a.projLabel()).SingleLine().MinWidth(0).Shrink(1)
		if a.screen == ScreenSettings {
			kit.Ic(c, "chevR", kit.S12)
			ui.Text(c, "设置").SingleLine().FontWeight(500).TextColor(a.tk.Tx1)
		}
	})
}

func (a *App) cmdk(c *ui.Context) {
	t := a.tk
	box := ui.ButtonBase(c).Width(250).Height(theme.Px(24)).Radius(t.RMd()).PaddingStart(8).PaddingEnd(6).Gap(6).AlignItems(ui.Center).
		FontSize(theme.Px(11.5)).TextColor(t.Tx3).Cursor(ui.CursorPointer).Shrink(0).Background(t.Fill1)
	if box.Hovered() {
		box.Background(t.Fill2)
	}
	if t.Glass() {
		box.Material(kit.GlassControl())
	}
	box.Transition(kit.Fade).OnClick(a.openPalette).Children(func() {
		kit.Ic(c, "search", kit.S12)
		ui.Text(c, "搜索文件、符号与命令").Grow(1).SingleLine()
		kit.Kbd(c, titleKey("⌘", "Ctrl"), "K")
	})
}
