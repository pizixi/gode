package app

import (
	"cmp"
	"slices"

	"github.com/egoist/mygo/ui"
)

const pRecentTabs = "editor.recentTabs"

func (a *App) workbenchShortcuts(c *ui.Context) bool {
	if !a.wsShown() || a.paletteOn || a.qp != nil || a.popup != "" || a.motionCatOpen {
		return false
	}
	terminal := a.termFocusWithin
	if terminal == nil {
		terminal = a.termFocus
	}
	inTerminal := a.visibleTerminal(terminal)
	if a.sideOpen && a.nav == "search" && a.sr.composing || inTerminal && (terminal.compose || terminal.find.open && terminal.find.composing) {
		return false
	}
	if a.shortcutHit(c, "toggleTerminal") {
		if !c.ShortcutRepeated() {
			a.toggleShortcutPanel("term")
		}
		return true
	}
	if a.shortcutHit(c, "newTerminal") {
		if !c.ShortcutRepeated() {
			a.newShortcutTerminal()
		}
		return true
	}
	if inTerminal {
		return false
	}
	switch {
	case a.shortcutHit(c, "projectReplace"):
		if !c.ShortcutRepeated() {
			a.openProjectReplace()
		}
	case a.shortcutHit(c, "problems"):
		if !c.ShortcutRepeated() {
			a.toggleShortcutPanel("problems")
		}
	case a.shortcutHit(c, "reopenTab"):
		if !c.ShortcutRepeated() {
			a.reopenClosed()
		}
	default:
		return a.editorTabShortcuts(c)
	}
	return true
}

func (a *App) editorTabShortcuts(c *ui.Context) bool {
	zone := a.ide.cz
	if a.bottomPanelMaximized() || a.filesFocus || zone.focusKnown && zone.focus != zoneEditor {
		return false
	}
	switch {
	case a.shortcutHit(c, "nextTab"):
		a.stepEditorTab(1)
	case a.shortcutHit(c, "prevTab"):
		a.stepEditorTab(-1)
	case a.shortcutHit(c, "splitRight"):
		if !c.ShortcutRepeated() {
			a.splitEditor(1)
		}
	case a.shortcutHit(c, "splitDown"):
		if !c.ShortcutRepeated() {
			a.splitEditor(2)
		}
	default:
		return false
	}
	return true
}

func (a *App) stepEditorTab(step int) {
	d := a.ide
	tabs := d.paneTabs(d.paneSel)
	if len(tabs) < 2 {
		return
	}
	index := a.tabIndex(*d.paneActive(d.paneSel))
	if index >= 0 && a.prefs.Bool(pRecentTabs, false) {
		current := tabs[index]
		tabs = slices.Clone(tabs)
		slices.SortStableFunc(tabs, func(x, y *ideTab) int { return cmp.Compare(y.visit, x.visit) })
		index = slices.Index(tabs, current)
		d.cycling = true
	}
	if index < 0 && step < 0 {
		index = 0
	}
	tab := tabs[(index+step+len(tabs))%len(tabs)]
	*d.paneActive(d.paneSel) = tab.id
	if tab.path != "" {
		d.sel = tab.path
	}
	a.focusEditor = tab
	uxLog.Info("快捷键切换标签", "组", d.paneSel, "标签", tab.id)
}

func (a *App) toggleShortcutPanel(tab string) {
	wasVisible := a.wsShown() && a.ide.bottomOpen && a.ide.bottomTab == tab
	a.screen = ScreenWork
	d := a.ide
	d.bottomTab, d.bottomOpen = tab, !wasVisible
	if wasVisible {
		a.ly.panelMax = false
		a.focusEditor = d.cur()
	} else if tab == "term" && (a.proj != "" || len(d.tps) > 0) {
		d.tpc().focusIt = true
	}
	uxLog.Info("快捷键切换底部面板", "面板", tab, "打开", d.bottomOpen)
}

func (a *App) newShortcutTerminal() {
	a.screen = ScreenWork
	if a.proj == "" {
		a.ide.bottomTab, a.ide.bottomOpen = "term", true
		return
	}
	a.newTerm()
}

func (a *App) openProjectReplace() {
	a.OpenSearch()
	a.sr.showRepl = true
}
