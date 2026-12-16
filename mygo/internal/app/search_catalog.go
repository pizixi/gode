package app

import (
	"context"
	"path"
	"slices"
	"strings"

	"gode/internal/vcs"
	"gode/internal/workspace"
)

type searchRoot struct {
	prefix  string
	checker vcs.IgnoreChecker
}

func openedSearchFiles(ctx context.Context, paths []string, include bool, roots []searchRoot, keep workspace.EntryFilter) []string {
	slices.Sort(paths)
	files := slices.DeleteFunc(slices.Compact(paths), func(name string) bool {
		for current := name; current != "." && current != "/"; current = path.Dir(current) {
			entry := workspace.Entry{Path: current, Name: path.Base(current), Dir: current != name}
			if !workspace.SearchableEntry(entry, include) || !keep(entry) {
				return true
			}
		}
		return false
	})
	if include {
		return files
	}
	return filterIgnoredPaths(ctx, files, roots)
}

func (a *App) searchRoots() []searchRoot {
	var roots []searchRoot
	if a.multiRoot() {
		for _, r := range a.repos {
			if ck, ok := r.repo.(vcs.IgnoreChecker); ok {
				roots = append(roots, searchRoot{prefix: r.name + "/", checker: ck})
			}
		}
	} else if ck, ok := a.repo.(vcs.IgnoreChecker); ok {
		roots = append(roots, searchRoot{checker: ck})
	}
	return roots
}

type searchCatalog struct {
	files           []string
	capped, ignored bool
	epoch           uint64
	scope           string
	include         string
	exclude         string
}

func collectSearchCatalog(ctx context.Context, fs workspace.FS, limit int, include bool, roots []searchRoot, keep workspace.EntryFilter) (files []string, capped bool) {
	files, capped = workspace.FilteredSearchFiles(ctx, fs, limit, include, keep)
	if include || ctx.Err() != nil {
		return
	}
	return filterIgnoredPaths(ctx, files, roots), capped
}

func filterIgnoredPaths(ctx context.Context, files []string, roots []searchRoot) []string {
	for _, root := range roots {
		var rels []string
		for _, file := range files {
			if strings.HasPrefix(file, root.prefix) {
				rels = append(rels, strings.TrimPrefix(file, root.prefix))
			}
		}
		var hit map[string]bool
		var err error
		if git, ok := root.checker.(*vcs.CLI); ok {
			hit, err = git.IgnoredIn(ctx, rels)
		} else {
			hit, err = root.checker.Ignored(rels)
		}
		if err != nil && ctx.Err() == nil {
			log.Warn("读取项目忽略规则失败", "err", err)
		}
		if len(hit) > 0 {
			files = slices.DeleteFunc(files, func(p string) bool {
				return strings.HasPrefix(p, root.prefix) && hit[strings.TrimPrefix(p, root.prefix)]
			})
		}
		if ctx.Err() != nil {
			break
		}
	}
	return files
}
