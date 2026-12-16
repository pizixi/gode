package app

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"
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
	a.stopWorkspaceScans()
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
	if session.state != lspReady || session.c == nil || !a.lspOn() || !a.prefs.Bool("lsp.workspaceDiag", true) {
		delete(a.lspH.wsScan, key)
		return
	}
	files, client, fs, gen := state.pending, session.c, a.ide.fs, a.lspH.workspaceGen
	mode, previous := a.lspWsMode(session), session.wsPrevID
	ctx, cancel := context.WithCancel(context.Background())
	state.cancel = cancel
	state.pending = nil
	state.Source = a.lspWsSourceLabel(mode)
	var opened map[string]*editor.Buffer
	if mode == "didopen" {
		opened = make(map[string]*editor.Buffer)
		for _, tabs := range [][]*ideTab{a.ide.tabs, a.ide.tabs2} {
			for _, tab := range tabs {
				if isFileTab(tab) && !tab.diff {
					opened[tab.path] = tab.buf
				}
			}
		}
		state.synced = make(map[string]bool)
	}
	current := func() bool {
		return gen == a.lspH.workspaceGen && a.lspH.wsScan[key] == state && a.lspH.sess[key] == session && session.c == client && session.state == lspReady && !state.Canceled
	}
	progress := func(path string, diagnostics []lsp.Diagnostic, checked int) {
		a.onUI(func() {
			if !current() {
				return
			}
			state.Checked = max(state.Checked, checked)
			if mode == "didopen" {
				state.synced[path] = true
				diagnostics = a.lspH.diags[path]
			}
			a.updateWorkspaceDiagnostics(path, diagnostics)
			a.lspH.gen++
		})
	}
	a.bg("lsp.ws."+session.spec.ID, func() func() {
		defer cancel()
		defer diag.SpanSlow("lsp", "工作区诊断", 8*time.Second, "server", session.spec.Name, "mode", mode)()
		var checked int
		var pull lsp.WorkspacePullResult
		var err error
		if mode == "pull" {
			pull, err = queuedDiagnostic(ctx, session, wsDiagTimeout, func(request context.Context) (lsp.WorkspacePullResult, error) {
				return client.WorkspaceDiagnosticContext(request, client.Diag, previous, wsDiagTimeout)
			})
			checked = max(pull.FilesChecked, len(pull.ByURI))
		} else {
			checked, err = scanWorkspaceFiles(ctx, session, client, fs, files, opened, progress)
		}
		return func() {
			if !current() {
				return
			}
			state.cancel, state.Scanning, state.Checked = nil, false, checked
			if mode == "didopen" {
				a.lspH.releaseAt = a.now().Add(wsDiagTimeout)
			}
			if err != nil {
				state.Err = err.Error()
				wsLog.Warn("工作区诊断失败", "server", session.spec.Name, "mode", mode, "err", err)
			} else {
				if mode == "pull" {
					session.wsPrevID = pull.ResultID
					for uri, diagnostics := range pull.ByURI {
						if relative := a.lspRelFromURI(uri); relative != "" {
							a.updateWorkspaceDiagnostics(relative, diagnostics)
						}
					}
				}
				wsLog.Info("工作区诊断完成", "server", session.spec.Name, "mode", mode, "files", checked)
			}
			a.lspH.gen++
			a.redraw()
		}
	})
}

func queuedDiagnostic[Result any](ctx context.Context, session *lspSess, timeout time.Duration, call func(context.Context) (Result, error)) (Result, error) {
	request, cancel := context.WithTimeout(ctx, timeout+2*time.Second)
	defer cancel()
	var result, empty Result
	var err error
	done := make(chan struct{})
	if !session.do(func() {
		defer close(done)
		result, err = call(request)
	}) {
		return empty, errors.New("诊断请求队列已满，请重新检查")
	}
	select {
	case <-done:
		return result, err
	case <-request.Done():
		if ctx.Err() != nil {
			return empty, ctx.Err()
		}
		return empty, errors.New("等待语言服务器超时，请重新检查")
	}
}

func scanWorkspaceFiles(ctx context.Context, session *lspSess, client *lsp.Client, fs workspace.FS, files []string, opened map[string]*editor.Buffer, progress func(string, []lsp.Diagnostic, int)) (int, error) {
	checked := 0
	for _, relative := range files {
		if err := ctx.Err(); err != nil {
			return checked, err
		}
		uri := lsp.PathToURI(fs.Abs(relative))
		var diagnostics []lsp.Diagnostic
		if client.Diag.DocumentPull {
			const timeout = 15 * time.Second
			result, err := queuedDiagnostic(ctx, session, timeout, func(request context.Context) (lsp.DocumentPullResult, error) {
				return client.DocumentDiagnosticContext(request, uri, "", timeout)
			})
			if err != nil {
				return checked, err
			}
			diagnostics = result.Items
		} else {
			var text string
			if buffer, found := opened[relative]; found {
				if buffer == nil {
					continue
				}
				text = buffer.String()
			} else {
				var err error
				text, err = workspace.ReadLimitContext(ctx, fs, relative, 400<<10)
				if err != nil || strings.IndexByte(text, 0) >= 0 {
					continue
				}
			}
			if err := ctx.Err(); err != nil {
				return checked, err
			}
			done := make(chan struct{})
			if !session.syncDiagnosticText(relative, uri, text, done) {
				return checked, errors.New("文档同步队列未就绪，请重新检查")
			}
			select {
			case <-done:
			case <-ctx.Done():
				return checked, ctx.Err()
			case <-time.After(10 * time.Second):
				return checked, errors.New("文档同步超时，请重新检查")
			}
		}
		checked++
		progress(relative, diagnostics, checked)
	}
	return checked, nil
}

func (a *App) updateWorkspaceDiagnostics(path string, diagnostics []lsp.Diagnostic) {
	if len(diagnostics) == 0 {
		delete(a.lspH.wsDiags, path)
		return
	}
	if a.lspH.wsDiags == nil {
		a.lspH.wsDiags = make(map[string][]lsp.Diagnostic)
	}
	a.lspH.wsDiags[path] = diagnostics
}

func (a *App) stopWorkspaceScans() {
	if a.lspH.wsPreparing != nil {
		a.lspH.wsPreparing()
		a.lspH.wsPreparing = nil
	}
	for _, state := range a.lspH.wsScan {
		state.stop()
	}
}

func (a *App) cancelWorkspaceDiag() {
	a.lspH.workspaceGen++
	a.stopWorkspaceScans()
	a.lspH.releaseAt = a.now()
	wsLog.Info("用户取消工作区诊断")
	a.redraw()
}

// 等待延迟推送结束后，释放仅为工作区检查打开的文件。分批排进原有串行队列。
func (a *App) releaseScanDocuments() time.Duration {
	hub := &a.lspH
	if hub.releaseAt.IsZero() {
		return 0
	}
	if wait := hub.releaseAt.Sub(a.now()); wait > 0 {
		return wait
	}
	hub.releaseAt = time.Time{}
	for key, s := range hub.sess {
		state := hub.wsScan[key]
		if state != nil && state.Scanning {
			continue
		}
		s.docsMu.Lock()
		var uris, paths []string
		for path, doc := range s.docs {
			if !doc.temporary || a.ide.tab(path) != nil {
				continue
			}
			if len(paths) == 64 {
				hub.releaseAt = a.now().Add(100 * time.Millisecond)
				break
			}
			paths = append(paths, path)
			uris = append(uris, doc.uri)
		}
		client := s.c
		if len(paths) > 0 && client != nil {
			if s.do(func() {
				for _, uri := range uris {
					if err := client.DidClose(uri); err != nil {
						lspLog.Warn("释放扫描文档失败", "err", err)
						return
					}
				}
			}) {
				for _, path := range paths {
					delete(s.docs, path)
					if state != nil {
						delete(state.synced, path)
					}
				}
			} else {
				hub.releaseAt = a.now().Add(time.Second)
			}
		}
		s.docsMu.Unlock()
	}
	if !hub.releaseAt.IsZero() {
		return max(time.Millisecond, hub.releaseAt.Sub(a.now()))
	}
	return 0
}
