package app

import (
	"path/filepath"
	"runtime"
	"strings"

	"gode/internal/workspace"
)

type treeCreateTarget struct {
	path      string
	selection bool
}

func (a *App) resolveCreateTarget() {
	target := a.fo.locate
	if target == nil {
		return
	}
	remaining := filepath.ToSlash(target.path)
	dir, fallback := "", false
	if remaining != "" && (workspace.IsExternalPath(remaining) || workspace.ValidPath(remaining) != nil) {
		remaining, fallback = "", true
	}
	for remaining != "" {
		name, rest, nested := strings.Cut(remaining, "/")
		entries := a.ide.listing(dir)
		if _, ready := a.ide.listCache[dir]; !ready {
			return
		}
		entry, found := createTargetChild(entries, name)
		if !found || !entry.Dir {
			fallback = !found || nested || !target.selection
			break
		}
		dir, remaining = entry.Path, rest
	}
	if dir == "" && a.multiRoot() {
		dir = a.repos[0].name
	}
	for parent := dir; parent != ""; parent = parentDir(parent) {
		a.ide.open[parent] = true
	}
	if fallback {
		a.ide.sel = dir
		uxLog.Info("文件树新建位置回退", "目录", dir)
	}
	a.fo.dir, a.fo.locate, a.fo.focus = dir, nil, true
	a.fo.fallback = a.fo.fallback || fallback
}

func createTargetChild(entries []workspace.Entry, name string) (workspace.Entry, bool) {
	for _, entry := range entries {
		if entry.Name == name {
			return entry, true
		}
	}
	if runtime.GOOS == "windows" {
		var match workspace.Entry
		for _, entry := range entries {
			if strings.EqualFold(entry.Name, name) {
				if match.Path != "" {
					return workspace.Entry{}, false
				}
				match = entry
			}
		}
		return match, match.Path != ""
	}
	return workspace.Entry{}, false
}
