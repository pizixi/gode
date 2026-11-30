package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

type legacyRuntime struct {
	Project, Workspace, Nav, ActiveTab, BottomTab, Active2 string
	EditorTabs, PinnedTabs, Tabs2, TreeOpen                []string
	SplitDir, PaneSel                                      int8
	SplitFrac                                              float32
	Cursors                                                map[string][2]int
	MdMode                                                 map[string]int8
	TermCount, TermSel                                     int
}

func (a *App) readLegacyRuntime(home string) (projectRuntime, bool) {
	data, err := os.ReadFile(filepath.Join(home, legacyStateFile))
	if err != nil {
		if !os.IsNotExist(err) {
			restoreLog.Warn("读取旧编辑状态失败", "err", err)
		}
		return projectRuntime{}, false
	}
	var old legacyRuntime
	if err := json.Unmarshal(data, &old); err != nil {
		restoreLog.Warn("旧编辑状态损坏", "err", err)
		return projectRuntime{}, false
	}
	bits := a.prefs.Int("layout.memIDE", 4)
	get := func(key string) float32 { return float32(a.prefs.Int("layout."+key, 0)) }
	layout := projectLayout{
		Nav: old.Nav, BottomTab: old.BottomTab, SideHidden: bits&4 == 0, BottomOpen: bits&2 != 0,
		Side: get(lySide), Panel: get(lyPanel), RightPanel: get(lyRightPanel),
		SideOutline: get(lySideOutline), SideTimeline: get(lySideTimeline), ScmGraph: get(lyScmGraph),
		TermList: float32(a.prefs.Int(pTermListW, 0)),
	}
	convert := func(paths []string, active string) savedEditor {
		group := savedEditor{Active: active}
		for _, path := range paths {
			group.Tabs = append(group.Tabs, savedTab{
				Path: path, Pinned: slices.Contains(old.PinnedTabs, path), Cursor: old.Cursors[path], Markdown: old.MdMode[path],
			})
		}
		return group
	}
	return projectRuntime{
		Project: old.Project, Workspace: old.Workspace, Layout: layout,
		Primary: convert(old.EditorTabs, old.ActiveTab), Secondary: convert(old.Tabs2, old.Active2),
		SplitDir: old.SplitDir, SplitFrac: old.SplitFrac, Pane: old.PaneSel, TreeOpen: old.TreeOpen,
		Bottom: savedTerminal{Labels: make([]string, min(max(old.TermCount, 0), 32)), Active: old.TermSel},
	}, true
}
