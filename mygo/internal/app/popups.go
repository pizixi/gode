package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

func (a *App) popOpen(key string, render func(open *bool)) {
	if a.popClosing == key && kit.Since(a.popCloseAt) >= kit.DurFast {
		a.popClosing, a.popSeen = "", ""
	}
	open := a.popup == key || a.popClosing == key
	if a.popup == key && a.popSeen != key {
		a.popSeen, a.popAt = key, kit.Now()
	}
	render(&open)
	if !open && a.popup == key {
		a.popClosing, a.popCloseAt, a.popup = key, kit.Now(), ""
		a.frameSoon()
	}
}

func (a *App) togglePop(key string) {
	if a.popup == key {
		a.popup = ""
	} else {
		a.popup = key
	}
}

func (a *App) popPanel(panel ui.Element, width float32) ui.Element {
	t := a.tk
	panel.Width(width).Background(t.Raised).Radius(t.RLg()).Padding(4).Border(1, t.Bd1)
	for _, shadow := range t.Shadow2() {
		panel.Shadow(shadow.X, shadow.Y, shadow.Blur, shadow.Spread, shadow.Color)
	}
	kit.Float(panel)
	return a.popIn(panel)
}

func (a *App) popIn(panel ui.Element) ui.Element {
	if a.popClosing != "" && kit.Since(a.popCloseAt) < kit.DurFast {
		a.frameSoon()
		return kit.PopOut(panel, a.popCloseAt)
	}
	if kit.Since(a.popAt) < kit.DurFast {
		a.frameSoon()
	}
	return kit.PopIn(panel, a.popAt)
}

func (a *App) mi(c *ui.Context, key, icon, text, right string, on bool) ui.Element {
	t := a.tk
	button := ui.ButtonBase(c).Key("mi-" + key).Height(theme.Px(26)).PaddingX(8).Gap(8).AlignItems(ui.Center).Justify(ui.Start).
		Cursor(ui.CursorPointer).Transition(kit.Fade)
	if on {
		button.Background(t.AcSoft).TextColor(t.AcTx)
	} else if button.Hovered() {
		button.Background(t.Fill1)
	}
	return button.Children(func() {
		if icon != "" {
			kit.Ic(c, icon, kit.S12)
		}
		ui.Text(c, text).Grow(1).SingleLine()
		if right != "" {
			ui.Text(c, right).FontSize(theme.FsCap).TextColor(t.Tx3)
		}
		if on {
			kit.Ic(c, "check", kit.S12)
		}
	})
}

func (a *App) openSettings(tab string) {
	a.screen = ScreenSettings
	a.cancelShortcutRecording()
	if tab != "" {
		a.setTab = resolveSetTabID(tab)
	}
	a.set.query = ""
}

func (a *App) dialogOpen(key string, wantOpen bool, render func(open *bool)) {
	if a.dlgClosing == key && kit.Since(a.dlgCloseAt) >= kit.DurFast {
		a.dlgClosing, a.dlgSeen = "", ""
	}
	open := wantOpen
	if a.dlgClosing == key && kit.Since(a.dlgCloseAt) < kit.DurFast {
		open = true
		a.frameSoon()
	} else if !wantOpen && a.dlgSeen == key && a.dlgClosing == "" {
		a.dlgClosing, a.dlgCloseAt = key, kit.Now()
		open = true
		a.frameSoon()
	}
	if open && a.dlgSeen != key {
		a.dlgSeen, a.dlgAt = key, kit.Now()
	}
	render(&open)
	if !open && wantOpen && a.dlgClosing == "" {
		a.dlgClosing, a.dlgCloseAt = key, kit.Now()
		a.frameSoon()
	}
}

func (a *App) dialogIn(key string, backdrop, panel ui.Element) {
	if a.dlgClosing == key && kit.Since(a.dlgCloseAt) < kit.DurFast {
		kit.DialogOut(backdrop, panel, a.dlgCloseAt, a.frameSoon)
		return
	}
	if a.dlgSeen != key {
		a.dlgSeen, a.dlgAt = key, kit.Now()
	}
	kit.DialogIn(backdrop, panel, a.dlgAt, a.frameSoon)
}

func (a *App) OpenSettingsTab(tab string) { a.openSettings(tab) }
