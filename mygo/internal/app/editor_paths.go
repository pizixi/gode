package app

import (
	"path/filepath"
	"runtime"
	"strings"

	"gode/internal/workspace"
)

func editorFilePath(filename string) string {
	if filename == "" {
		return ""
	}
	if workspace.IsExternalPath(filename) {
		return filepath.Clean(filename)
	}
	return filepath.ToSlash(filepath.Clean(filename))
}

func (model *ide) filePath(filename string) string {
	filename = editorFilePath(filename)
	if runtime.GOOS != "windows" {
		return filename
	}
	for _, group := range [][]*ideTab{model.tabs, model.tabs2} {
		for _, tab := range group {
			if !isFileTab(tab) || tab.diff || !strings.EqualFold(tab.path, filename) {
				continue
			}
			if tab.path != filename {
				if multi, ok := workspace.Unwrap(model.fs).(*workspace.Multi); ok {
					left, _, _ := multi.Split(tab.path)
					right, _, _ := multi.Split(filename)
					if left != right {
						continue
					}
				}
			}
			return tab.path
		}
	}
	return filename
}

func (a *App) wsRel(path string) string {
	if a.multiRoot() {
		rel, ok := a.wsRelMulti(path)
		if !ok && !filepath.IsAbs(path) && len(a.repos) > 0 {
			return a.repos[0].name + "/" + strings.TrimPrefix(filepath.ToSlash(path), "./")
		}
		return rel
	}
	if rel, ok := a.underProj(path); ok {
		return rel
	}
	return filepath.ToSlash(path)
}

func (a *App) underProj(path string) (string, bool) {
	if rel, ok := relUnder(a.proj, path); ok {
		return rel, true
	}
	if a.proj != "" && a.projRealOf != a.proj {
		a.projRealOf = a.proj
		a.projReal, _ = filepath.EvalSymlinks(a.proj)
	}
	if a.proj == "" {
		return "", false
	}
	return relUnder(a.projReal, path)
}

func relUnder(root, path string) (string, bool) {
	if root == "" || !filepath.IsAbs(path) {
		return "", false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	if rel == "." {
		return "", true
	}
	return filepath.ToSlash(rel), true
}
