package app

import (
	"context"
	"path/filepath"
	"sort"
	"time"

	"gode/internal/diag"
	"gode/internal/lsp"
	"gode/internal/workspace"
)

var wsLog = diag.L("lsp.workspace")

const wsDiagTimeout = 30 * time.Second

// lspWorkspaceScan 按各会话能力启动工作区诊断(服务器 pull / 逐文件拉取 / didOpen 扫盘),彼此独立。
func (a *App) lspWorkspaceScan() {
	if a.proj == "" || !a.lspOn() || !a.prefs.Bool("lsp.workspaceDiag", true) {
		return
	}
	if a.lspH.wsPreparing != nil {
		a.lspH.wsPreparing()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.lspH.workspaceGen++
	a.lspH.wsPreparing, a.lspH.wsScan, a.lspH.wsCutoff = cancel, nil, 0
	gen, project, limit := a.lspH.workspaceGen, a.proj, a.workspaceDiagLimit()
	fs, cached, epoch := a.ide.fs, a.ide.filesCache, a.ide.filesEpoch
	include, roots := a.prefs.Bool("lsp.workspaceDiagGitignore", false), a.searchRoots()
	a.bg("lsp.ws.prepare", func() func() {
		defer cancel()
		defer diag.SpanSlow("lsp", "准备工作区诊断", 200*time.Millisecond)()
		files := cached
		if files == nil {
			files, _ = collectProjectFiles(ctx, fs)
		}
		candidates := workspaceCandidates(ctx, files, include, roots)
		groups := workspaceServers(ctx, fs, project, capFiles(candidates, limit))
		return func() {
			if a.lspH.workspaceGen != gen || a.proj != project {
				return
			}
			a.lspH.wsPreparing = nil
			if !a.lspOn() || !a.prefs.Bool("lsp.workspaceDiag", true) {
				return
			}
			if cached == nil && epoch == a.ide.filesEpoch {
				a.ide.filesCache = files
				a.ide.filesEpoch++
			}
			if len(candidates) > limit {
				a.lspH.wsCutoff = limit
			}
			a.lspWorkspaceStart(groups)
		}
	})
}

func workspaceCandidates(ctx context.Context, files []string, include bool, roots []searchRoot) []string {
	var candidates []string
	for _, file := range files {
		if ctx.Err() != nil {
			return nil
		}
		if lsp.ForFile(file) != nil {
			candidates = append(candidates, file)
		}
	}
	if !include {
		candidates = filterIgnoredPaths(ctx, candidates, roots)
	}
	sort.Strings(candidates)
	return candidates
}

type workspaceServer struct {
	spec *lsp.Spec
	root string
}

func workspaceServers(ctx context.Context, fs workspace.FS, project string, files []string) map[workspaceServer][]string {
	groups := make(map[workspaceServer][]string)
	roots := make(map[workspaceServer]string)
	for _, file := range files {
		if ctx.Err() != nil {
			return nil
		}
		spec, absolute := lsp.ForFile(file), fs.Abs(file)
		dir := workspaceServer{spec: spec, root: filepath.Dir(absolute)}
		root, found := roots[dir]
		if !found {
			root = spec.Root(absolute, project)
			roots[dir] = root
		}
		server := workspaceServer{spec: spec, root: root}
		groups[server] = append(groups[server], file)
	}
	return groups
}

// capFiles 取前 limit 个(已排序)。
func capFiles(files []string, limit int) []string {
	if len(files) > limit {
		return files[:limit]
	}
	return files
}

func (a *App) lspWorkspaceStart(groups map[workspaceServer][]string) {
	for server, files := range groups {
		session := a.lspForRoot(server.spec, server.root)
		key := server.root + "|" + server.spec.ID
		state := a.lspWsScanSt(key)
		*state = lspWsScan{Scanning: true, Total: len(files), Server: server.spec.Name, pending: files}
		a.resumeWorkspaceScan(key, session)
	}
	a.redraw()
}

func (a *App) resumeWorkspaceScan(key string, session *lspSess) {
	state := a.lspH.wsScan[key]
	if state == nil || state.pending == nil || session.state == lspStarting {
		return
	}
	if session.state != lspReady || !a.lspOn() || !a.prefs.Bool("lsp.workspaceDiag", true) {
		delete(a.lspH.wsScan, key)
		return
	}
	files, gen := state.pending, a.lspH.workspaceGen
	state.pending = nil
	state.Source = a.lspWsSourceLabel(a.lspWsMode(session))
	a.bg("lsp.ws."+session.spec.ID, func() func() {
		return a.lspWsRun(session, key, gen, files)
	})
}

func (a *App) lspWsRun(s *lspSess, key string, gen int, files []string) func() {
	mode := a.lspWsMode(s)
	end := diag.SpanSlow("lsp", "工作区诊断", 8*time.Second, "server", s.spec.Name, "mode", mode)
	var (
		checked  int
		errMsg   string
		canceled bool
	)
	switch mode {
	case "pull":
		checked, errMsg = a.lspWsServerPull(s, key, gen)
	case "docpull":
		checked, errMsg, canceled = a.lspWsDocPull(s, key, gen, files)
	default:
		checked, errMsg, canceled = a.lspWsDidOpen(s, key, gen, files)
	}
	end()
	source := a.lspWsSourceLabel(mode)
	return func() {
		if gen != a.lspH.workspaceGen {
			return
		}
		if mode == "didopen" {
			for _, rel := range files {
				if ds := a.lspH.diags[rel]; len(ds) > 0 {
					a.lspWsSetFile(key, rel, ds)
				} else {
					a.lspWsClearFile(rel)
				}
			}
		}
		st := a.lspWsScanSt(key)
		st.Scanning = false
		st.Checked = checked
		st.Source = source
		if errMsg != "" {
			st.Err = errMsg
		}
		st.Canceled = canceled
		if checked > 0 && errMsg == "" {
			wsLog.Info("工作区诊断完成", "server", s.spec.Name, "mode", mode, "files", checked, "source", source)
		}
		a.lspH.gen++
		a.redraw()
	}
}

func (a *App) lspWsCanceled(gen int, s *lspSess) bool {
	if gen != a.lspH.workspaceGen {
		if s.c != nil {
			s.c.CancelRequest(s.c.LastRequestID())
		}
		return true
	}
	return false
}

func (a *App) lspWsServerPull(s *lspSess, key string, gen int) (int, string) {
	if s.c == nil {
		return 0, "语言服务器未就绪"
	}
	prev := s.wsPrevID
	var res lsp.WorkspacePullResult
	var err error
	done := make(chan struct{})
	s.do(func() {
		defer close(done)
		res, err = s.c.WorkspaceDiagnostic(s.c.Diag, prev, wsDiagTimeout)
	})
	select {
	case <-done:
	case <-time.After(wsDiagTimeout + 2*time.Second):
		err = errTimeout("workspace/diagnostic")
		s.c.CancelRequest(s.c.LastRequestID())
	}
	if a.lspWsCanceled(gen, s) {
		return res.FilesChecked, ""
	}
	if err != nil {
		wsLog.Warn("工作区 pull 失败", "server", s.spec.Name, "err", err.Error())
		return res.FilesChecked, err.Error()
	}
	s.wsPrevID = res.ResultID
	a.lspWsMergePull(s, key, res.ByURI)
	return max(res.FilesChecked, len(res.ByURI)), ""
}

func (a *App) lspWsDocPull(s *lspSess, key string, gen int, files []string) (int, string, bool) {
	if s.c == nil {
		return 0, "语言服务器未就绪", false
	}
	n := 0
	for i, rel := range files {
		if a.lspWsCanceled(gen, s) {
			return n, "", true
		}
		a.onUI(func() {
			st := a.lspWsScanSt(key)
			st.Checked = i
		})
		uri := lsp.PathToURI(filepath.Join(a.proj, rel))
		var docRes lsp.DocumentPullResult
		var err error
		done := make(chan struct{})
		s.do(func() {
			defer close(done)
			docRes, err = s.c.DocumentDiagnostic(uri, "", 15*time.Second)
		})
		select {
		case <-done:
		case <-time.After(17 * time.Second):
			err = errTimeout("textDocument/diagnostic")
			s.c.CancelRequest(s.c.LastRequestID())
		}
		if a.lspWsCanceled(gen, s) {
			return n, "", true
		}
		if err != nil {
			wsLog.Warn("逐文件拉取失败", "path", rel, "err", err.Error())
			return n, "超时 30 s", false
		}
		if len(docRes.Items) > 0 {
			a.lspWsSetFile(key, rel, docRes.Items)
		} else {
			a.lspWsClearFile(rel)
		}
		n++
	}
	a.onUI(func() {
		st := a.lspWsScanSt(key)
		st.Checked = n
	})
	return n, "", false
}

func (a *App) lspWsDidOpen(s *lspSess, key string, gen int, files []string) (int, string, bool) {
	n := 0
	for i, rel := range files {
		if a.lspWsCanceled(gen, s) {
			if s.c != nil {
				s.c.CancelRequest(s.c.LastRequestID())
			}
			return n, "", true
		}
		a.onUI(func() {
			st := a.lspWsScanSt(key)
			st.Checked = i
		})
		text, ok := a.ide.fileText(rel)
		if !ok {
			continue
		}
		uri := lsp.PathToURI(filepath.Join(a.proj, rel))
		done := make(chan struct{})
		if !s.syncDiagnosticText(rel, uri, text, done) {
			return n, "文档同步队列未就绪，请重新检查", false
		}
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			s.c.CancelRequest(s.c.LastRequestID())
		}
		n++
	}
	return n, "", false
}

func (a *App) lspWsMergePull(s *lspSess, key string, byURI map[string][]lsp.Diagnostic) {
	a.onUI(func() {
		if a.lspH.wsDiags == nil {
			a.lspH.wsDiags = map[string][]lsp.Diagnostic{}
		}
		for uri, ds := range byURI {
			rel := a.lspRelFromURI(uri)
			if rel == "" {
				continue
			}
			if len(ds) == 0 {
				delete(a.lspH.wsDiags, rel)
			} else {
				a.lspH.wsDiags[rel] = ds
			}
		}
		a.redraw()
	})
	_ = s
	_ = key
}

func (a *App) lspWsSetFile(key, rel string, ds []lsp.Diagnostic) {
	a.onUI(func() {
		if a.lspH.wsDiags == nil {
			a.lspH.wsDiags = map[string][]lsp.Diagnostic{}
		}
		a.lspH.wsDiags[rel] = ds
		a.lspH.gen++
		a.redraw()
	})
	_ = key
}

func (a *App) lspWsClearFile(rel string) {
	a.onUI(func() {
		delete(a.lspH.wsDiags, rel)
		a.redraw()
	})
}

func errTimeout(method string) error {
	return &diagTimeout{method: method}
}

type diagTimeout struct{ method string }

func (e *diagTimeout) Error() string { return e.method + " 超时(30s)" }

// cancelWorkspaceDiag 取消当前代次并通知各服务器。
func (a *App) cancelWorkspaceDiag() {
	a.lspH.workspaceGen++
	if a.lspH.wsPreparing != nil {
		a.lspH.wsPreparing()
		a.lspH.wsPreparing = nil
	}
	for _, s := range a.lspH.sess {
		if s.c != nil {
			s.c.CancelRequest(s.c.LastRequestID())
		}
	}
	for _, st := range a.lspH.wsScan {
		if st.Scanning {
			st.Canceled = true
			st.Scanning = false
			st.pending = nil
		}
	}
	wsLog.Info("用户取消工作区诊断")
	a.redraw()
}
