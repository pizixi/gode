package app

import (
	"context"
	"path/filepath"

	"gode/internal/lsp"
	"gode/internal/workspace"
)

// lspWsScan 记录单个(项目根 + 服务器)的工作区诊断进度与结果摘要。
type lspWsScan struct {
	Scanning bool
	Checked  int
	Total    int
	pending  []string
	cancel   context.CancelFunc
	synced   map[string]bool
	Source   string // 服务器 pull / 逐文件拉取 / 逐个打开扫描
	Err      string
	Server   string
	Canceled bool
}

func (state *lspWsScan) stop() {
	if state.cancel != nil {
		state.cancel()
		state.cancel = nil
	}
	state.pending, state.synced = nil, nil
	if state.Scanning {
		state.Canceled, state.Scanning = true, false
	}
}

func (a *App) lspWsScanSt(key string) *lspWsScan {
	if a.lspH.wsScan == nil {
		a.lspH.wsScan = map[string]*lspWsScan{}
	}
	if st := a.lspH.wsScan[key]; st != nil {
		return st
	}
	st := &lspWsScan{}
	a.lspH.wsScan[key] = st
	return st
}

func (a *App) lspWsMode(s *lspSess) string {
	if s.c == nil {
		return "didopen"
	}
	if s.c.Diag.WorkspacePull {
		return "pull"
	}
	if s.c.Diag.DocumentPull {
		return "docpull"
	}
	return "didopen"
}

func (a *App) lspWsSourceLabel(mode string) string {
	switch mode {
	case "pull":
		return "服务器 pull"
	case "docpull":
		return "逐文件拉取"
	default:
		return "逐个打开扫描"
	}
}

type lspPaths struct {
	project, real string
	roots         []workspace.Root
}

func (a *App) lspPaths() lspPaths {
	paths := lspPaths{project: a.proj}
	if a.projRealOf == a.proj {
		paths.real = a.projReal
	}
	if a.ide != nil {
		if multi, ok := workspace.Unwrap(a.ide.fs).(*workspace.Multi); ok {
			paths.roots = multi.Roots()
		}
	}
	return paths
}

func (paths lspPaths) resolve(absolute string) (string, bool) {
	if !filepath.IsAbs(absolute) {
		return "", false
	}
	if len(paths.roots) > 0 {
		for _, root := range paths.roots {
			if relative, ok := relUnder(root.FS.Abs(""), absolute); ok && relative != "" {
				return root.Name + "/" + relative, true
			}
		}
	} else {
		if relative, ok := relUnder(paths.project, absolute); ok {
			return relative, relative != ""
		}
		if relative, ok := relUnder(paths.real, absolute); ok {
			return relative, relative != ""
		}
	}
	return filepath.Clean(absolute), false
}

func (a *App) locRel(location lsp.Location) (string, bool) {
	filename, local := a.lspPaths().resolve(lsp.URIToPath(location.URI))
	if filename != "" && a.ide != nil {
		filename = a.ide.filePath(filename)
	}
	return filename, local
}

func (a *App) lspRelFromURI(uri string) string {
	if relative, ok := a.lspPaths().resolve(lsp.URIToPath(uri)); ok {
		return relative
	}
	return ""
}
