package app

import (
	"path"

	"gode/internal/kit"
)

const (
	vConflict = "conflict"
	vGraph    = "graph"
)

func virtID(kind, ref string) string {
	if ref == "" {
		return "v:" + kind
	}
	return "v:" + kind + ":" + ref
}

func (tab *ideTab) isVirt() bool { return tab != nil && tab.virt != "" }

func (d *ide) openVirtual(kind, ref string, pin bool) *ideTab {
	d.reveal()
	id := virtID(kind, ref)
	if tab := d.tab(id); tab != nil {
		if pin {
			tab.preview = false
		}
		d.active = id
		return tab
	}
	tab := &ideTab{id: id, virt: kind, ref: ref, preview: !pin}
	d.addTab(tab)
	d.sel = ""
	return tab
}

func (a *App) OpenWorkspaceTab(kind, ref string) {
	if kind != vConflict && kind != vGraph {
		return
	}
	a.ide.openVirtual(kind, ref, true)
	a.revealWorkspace()
}

func (a *App) ensureWorkspace() { a.screen = ScreenWork }

func (a *App) revealWorkspace() {
	a.ensureWorkspace()
	a.flashAt = kit.Now()
}

func (a *App) tabTitle(tab *ideTab) string {
	switch tab.virt {
	case vConflict:
		return tab.ref + " (合并冲突)"
	case vGraph:
		if entry := a.activeRepo(); entry != nil && a.repoCount() > 1 {
			return "图谱 · " + entry.name
		}
		return "Git 图谱"
	}
	return tab.title()
}

func (a *App) tabIcon(tab *ideTab) string {
	if tab.isVirt() {
		return "fork"
	}
	return fileIcon(path.Base(tab.path))
}

func (a *App) togglePanelMax() {
	a.ly.panelMax = !a.ly.panelMax
	if a.ly.panelMax {
		a.screen, a.ide.bottomOpen = ScreenWork, true
	}
}
