package app

import (
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/lsp"
	"gode/internal/workspace"
)

var lspLog = diag.L("app.lsp")

// 语言服务(LSP)接入:打开文件时按扩展名选服务器(rust-analyzer / gopls / Pyright / lua-language-server …),
// 后台启动并同步文本;诊断画成波浪线并汇入「问题」面板与状态栏;悬停 / 转到定义 / 引用 / 补全
// 优先问服务器,服务器没装、还在启动或没答案时退回本地符号索引。
// 服务器没装时在「问题」面板给出安装命令,一键在终端里运行(用户看得见进度),装完点「重新检测」。

type lspState int

const (
	lspStarting lspState = iota
	lspReady
	lspMissing // 没装
	lspFailed  // 装了但启动 / 握手失败
)

type lspDoc struct {
	uri       string
	temporary bool
	ver       int
	bufVer    uint64
	buffer    weak.Pointer[editor.Buffer]
	changedAt time.Time
}

// lspSess 是一个(项目根 + 服务器)会话。
type lspSess struct {
	spec     *lsp.Spec
	root     string
	state    lspState
	err      string
	c        *lsp.Client
	cmd      *exec.Cmd
	docs     map[string]*lspDoc // 项目相对路径 → 同步状态
	docsMu   sync.Mutex
	work     string    // 服务器正在做的事(索引进度)
	restarts int       // 自动重启次数
	uiAt     time.Time // 安装卡入场动画起点
	wsPrevID string    // 工作区拉取增量 id

	qmu     sync.Mutex
	q       chan func() // 串行发送通道:保证 didOpen / didChange / 请求按序
	stopped bool
}

// do 把一件事排进该会话的串行队列。
func (s *lspSess) do(f func()) bool {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	if s.stopped {
		return false
	}
	if s.q == nil {
		s.q = make(chan func(), 512)
		go func(q chan func()) {
			defer diag.Recover("lsp.queue")
			for f := range q {
				f()
			}
		}(s.q)
	}
	select {
	case s.q <- f:
		return true
	default: // 队列满了(服务器卡死):丢弃,免得拖住界面
		return false
	}
}

func (session *lspSess) stopQueue() {
	session.qmu.Lock()
	defer session.qmu.Unlock()
	if !session.stopped && session.q != nil {
		close(session.q)
	}
	session.stopped = true
}

// barrier 等队列里此前排的事都做完。
func (s *lspSess) barrier() bool {
	done := make(chan struct{})
	if !s.do(func() { close(done) }) {
		return false
	}
	select {
	case <-done:
		return true
	case <-time.After(3 * time.Second):
		return false
	}
}

type languageRoot struct {
	root    string
	epoch   uint64
	busy    bool
	checked time.Time
}

type lspHub struct {
	roots        map[workspaceServer]*languageRoot
	releaseAt    time.Time
	sess         map[string]*lspSess
	diags        map[string][]lsp.Diagnostic // 项目相对路径 → 诊断(已打开 + publish)
	wsDiags      map[string][]lsp.Diagnostic // 工作区扫描单独存储
	wsScan       map[string]*lspWsScan       // 各会话扫描状态
	wsPrevID     map[string]string           // 增量拉取 previousResultId
	gen          int                         // 诊断变化计数
	workspaceGen int                         // 工作区扫盘代次(取消旧任务)
	wsPreparing  func()
	wsCutoff     int
	noted        map[string]bool         // 已提示过「没装」的服务器
	outline      map[string]outlineEntry // 文件 → LSP 大纲缓存
}

// onUI 回到界面线程执行(没有窗口的测试里直接执行)。
func (a *App) onUI(f func()) {
	if a.win == nil { // 测试:攒着,由 drainUI 在测试线程里执行(后台线程不能直接改界面状态)
		a.pmu.Lock()
		a.pend = append(a.pend, f)
		a.pmu.Unlock()
		return
	}
	a.win.Update(f)
}

// drainUI 执行攒下的界面回调(只在没有窗口的测试里有东西)。
func (a *App) drainUI() {
	a.pmu.Lock()
	fs := a.pend
	a.pend = nil
	a.pmu.Unlock()
	for _, f := range fs {
		f()
	}
}

// lspOn 当前能不能用语言服务:真实项目 + 偏好开着。
func (a *App) lspOn() bool { return a.proj != "" && a.prefs.Bool("editor.lsp", true) }

// lspStop 在后台优雅关闭一台语言服务器并确保进程被杀(Shutdown 可能卡住,所以不在界面线程做)。
// 调用方必须把 c / cmd 当场取出再传进来:不能让 goroutine 回头读 s.c / s.cmd,
// 否则调用方随后把它们置 nil 就是数据竞争,旧进程还可能漏杀。c 为 nil 时什么都不做。
func lspStop(c *lsp.Client, cmd *exec.Cmd) {
	if c == nil {
		return
	}
	go func() {
		defer diag.Recover("lsp.stop")
		c.Shutdown()
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}()
}

// lspReset 项目切换 / 退出时结束所有服务器。
func (a *App) lspReset() {
	a.closeCompletion()
	a.stopWorkspaceScans()
	for _, s := range a.lspH.sess {
		s.stopQueue()
		lspStop(s.c, s.cmd)
	}
	a.lspH = lspHub{workspaceGen: a.lspH.workspaceGen + 1}
}

// lspFor 取文件所属的服务器会话;首次用到时启动(后台)。没有对应服务器返回 nil。
func (a *App) lspFor(rel string) *lspSess {
	if !a.lspOn() {
		return nil
	}
	spec := lsp.ForFile(rel)
	if spec == nil {
		return nil
	}
	abs := a.absPath(rel)
	fallback := a.proj
	if workspace.IsExternalPath(rel) {
		fallback = filepath.Dir(abs)
		lspLog.Debug("工作区外文件接语言服务", "path", abs, "root", fallback)
	}
	hub := &a.lspH
	key := workspaceServer{spec: spec, root: filepath.Dir(abs)}
	lookup := hub.roots[key]
	if lookup == nil {
		if hub.roots == nil || len(hub.roots) >= 1024 {
			hub.roots = make(map[workspaceServer]*languageRoot)
		}
		lookup = &languageRoot{}
		hub.roots[key] = lookup
	}
	now := a.now()
	if !lookup.busy && (lookup.root == "" || lookup.epoch != a.ide.filesEpoch || now.Sub(lookup.checked) >= time.Minute) {
		lookup.busy, lookup.epoch = true, a.ide.filesEpoch
		a.bg("查找语言服务根目录", func() func() {
			defer diag.SpanSlow("lsp", "查找语言服务根目录", 100*time.Millisecond)()
			root := spec.Root(abs, fallback)
			return func() {
				if hub.roots[key] != lookup {
					return
				}
				lookup.busy, lookup.checked, lookup.root = false, a.now(), root
			}
		})
	}
	if lookup.root == "" {
		return nil
	}
	return a.lspForRoot(spec, lookup.root)
}

func (a *App) lspForRoot(spec *lsp.Spec, root string) *lspSess {
	key := root + "|" + spec.ID
	if s := a.lspH.sess[key]; s != nil {
		return s
	}
	if a.lspH.sess == nil {
		a.lspH.sess = map[string]*lspSess{}
	}
	s := &lspSess{spec: spec, root: root, docs: map[string]*lspDoc{}}
	a.lspH.sess[key] = s
	a.lspStart(key, s)
	return s
}

func (a *App) lspStart(key string, s *lspSess) {
	s.state, s.err = lspStarting, ""
	hub := &a.lspH
	a.bg("lsp.start", func() func() {
		defer diag.Recover("lsp.start")
		bin, ok := s.spec.Find()
		if !ok {
			return func() {
				if hub.sess[key] != s {
					return
				}
				s.state = lspMissing
				a.resumeWorkspaceScan(key, s)
				install := s.spec.Install
				if !a.lspAutoInstall() {
					install = lspWindowsInstallHint
				}
				a.outAppend(outLSP, "未找到 "+s.spec.Name+"("+s.spec.Lang+");安装:"+install)
				if hub.noted == nil {
					hub.noted = map[string]bool{}
				}
				if !hub.noted[s.spec.ID] {
					hub.noted[s.spec.ID] = true
					a.toast = "未检测到 " + s.spec.Name + ":在底部「问题」面板查看安装说明"
				}
			}
		}
		end := diag.SpanSlow("lsp", "启动语言服务器", 5*time.Second, "server", s.spec.Name)
		c, cmd, err := s.spec.Start(bin, s.root, lsp.Handlers{
			Diagnostics: func(p lsp.PublishDiagnostics) { a.onUI(func() { a.lspDiags(s, p) }) },
			Log: func(level int, msg string) {
				if level <= 2 { // 只收错误与警告,Info / Log 太吵
					a.onUI(func() { a.outAppend(outLSP, s.spec.Name+": "+msg) })
				}
			},
			Progress: func(title, msg string, done bool) {
				a.onUI(func() {
					if done {
						s.work = ""
					} else {
						s.work = strings.TrimSpace(title + " " + msg)
					}
				})
			},
		}, func(line string) { a.onUI(func() { a.outAppend(outLSP, s.spec.Name+": "+line) }) })
		end()
		return func() {
			if hub.sess[key] != s { // 期间项目换了:这个服务器作废
				lspStop(c, cmd)
				return
			}
			if err != nil {
				s.state, s.err = lspFailed, err.Error()
				a.resumeWorkspaceScan(key, s)
				diag.L("lsp").Warn("语言服务器启动失败", "server", s.spec.Name, "bin", bin, "root", s.root, "err", err)
				a.outAppend(outLSP, s.spec.Name+" 启动失败:"+err.Error())
				return
			}
			s.docsMu.Lock()
			s.c, s.cmd, s.state = c, cmd, lspReady
			s.docs = make(map[string]*lspDoc)
			s.docsMu.Unlock()
			a.outAppend(outLSP, s.spec.Name+" 已启动("+s.root+")")
			a.resumeWorkspaceScan(key, s)
			go func() { // 服务器退出:自动重启(带退避)
				defer diag.Recover("lsp.watch")
				<-c.Done()
				a.onUI(func() {
					if hub.sess[key] == s {
						a.lspOnCrash(key, s)
					}
				})
			}()
		}
	})
}

// lspRetry 丢掉会话(含「没装」的)让它重新检测并启动。
func (a *App) lspRetry(s *lspSess) {
	for k, v := range a.lspH.sess {
		if v == s {
			delete(a.lspH.sess, k)
			if state := a.lspH.wsScan[k]; state != nil {
				state.stop()
			}
			delete(a.lspH.wsScan, k)
		}
	}
	delete(a.lspH.noted, s.spec.ID)
	s.stopQueue()
	lspStop(s.c, s.cmd)
	a.redraw()
}

// ───────── 文本同步 ─────────

// lspTick 每帧对当前文件标签调用:首次 didOpen,编辑停顿 250 ms 后 didChange,并把诊断铺到编辑器上。
func (a *App) lspTick(tb *ideTab) time.Duration {
	a.drainUI()
	if tb.buf == nil || tb.diff || tb.virt != "" {
		return 0
	}
	s := a.lspFor(tb.path)
	if previous := tb.languageSession; previous != nil && s != nil && previous != s {
		previous.closeDocument(tb.path)
		delete(a.lspH.outline, tb.path)
	}
	tb.languageSession = s
	if s == nil || s.state != lspReady {
		return 0
	}
	wait := s.syncBuffer(tb, func() string { return lsp.PathToURI(a.absPath(tb.path)) }, time.Now())
	a.lspApplyDiags(tb)
	if wait == 0 {
		a.lspInlayTick(tb, s)
		if a.scopeOn() {
			a.scheduleLspSymbols(tb.path)
		}
	}
	return wait
}

func (s *lspSess) tracks(path string) bool {
	s.docsMu.Lock()
	defer s.docsMu.Unlock()
	return s.docs[path] != nil
}

func (session *lspSess) syncBufferNow(tab *ideTab, uri string) bool {
	return session.syncBuffer(tab, func() string { return uri }, time.Time{}) == 0
}

func (s *lspSess) syncBuffer(tab *ideTab, uri func() string, now time.Time) time.Duration {
	s.docsMu.Lock()
	defer s.docsMu.Unlock()
	snapshot := tab.buf.Snapshot()
	doc := s.docs[tab.path]
	if doc != nil && doc.buffer.Value() == tab.buf {
		if doc.bufVer == snapshot.Version() {
			return 0
		}
		if !now.IsZero() {
			if doc.changedAt.IsZero() {
				doc.changedAt = now
			}
			if remaining := 250*time.Millisecond - now.Sub(doc.changedAt); remaining > 0 {
				return remaining
			}
		}
	}
	if !s.queueDocumentLocked(tab.path, uri(), lspDoc{bufVer: snapshot.Version(), buffer: weak.Make(tab.buf)}, snapshot.String, nil) {
		return 100 * time.Millisecond
	}
	return 0
}

func (s *lspSess) syncDiagnosticText(path, uri, text string, done chan struct{}) bool {
	s.docsMu.Lock()
	defer s.docsMu.Unlock()
	if doc := s.docs[path]; doc != nil {
		if buffer := doc.buffer.Value(); buffer != nil {
			snapshot := buffer.Snapshot()
			return s.queueDocumentLocked(path, uri, lspDoc{bufVer: snapshot.Version(), buffer: doc.buffer}, snapshot.String, done)
		}
	}
	return s.queueDocumentLocked(path, uri, lspDoc{temporary: done != nil}, func() string { return text }, done)
}

func (s *lspSess) queueDocumentLocked(path, uri string, next lspDoc, text func() string, done chan struct{}) bool {
	previous, client := s.docs[path], s.c
	next.uri = uri
	next.ver = 1
	if previous != nil {
		next.ver = previous.ver + 1
	}
	lang, version := s.spec.LangID(path), next.ver
	if client == nil || !s.do(func() {
		if done != nil {
			defer close(done)
		}
		if previous == nil {
			_ = client.DidOpen(uri, lang, version, text())
		} else {
			_ = client.DidChange(uri, version, text())
		}
	}) {
		return false
	}
	s.docs[path] = &next
	return true
}

func (s *lspSess) closeDocument(path string) bool {
	s.docsMu.Lock()
	defer s.docsMu.Unlock()
	doc, client := s.docs[path], s.c
	if doc == nil {
		return true
	}
	if client != nil && !s.do(func() {
		if err := client.DidClose(doc.uri); err != nil {
			lspLog.Warn("通知文档关闭失败", "err", err)
		}
	}) {
		return false
	}
	delete(s.docs, path)
	return true
}

func (a *App) closeLanguageFile(path string) {
	delete(a.lspH.outline, path)
	delete(a.lspH.diags, path)
	a.lspH.gen++
	for key, s := range a.lspH.sess {
		if scan := a.lspH.wsScan[key]; scan != nil && scan.synced[path] {
			if scan.Scanning {
				s.docsMu.Lock()
				if doc := s.docs[path]; doc != nil {
					doc.temporary = true
				}
				s.docsMu.Unlock()
				continue
			}
			delete(scan.synced, path)
		}
		if !s.closeDocument(path) {
			lspLog.Warn("关闭文档时同步队列已满", "path", path)
		}
	}
}

// lspSaved 文件保存后通知服务器(先把挂起的修改发出去)。
func (a *App) lspSaved(rel string) {
	s := a.lspFor(rel)
	if s == nil || s.state != lspReady {
		return
	}
	uri := lsp.PathToURI(a.absPath(rel))
	if tab := a.ide.tab(rel); tab != nil && tab.buf != nil && !s.syncBufferNow(tab, uri) {
		return
	}
	if s.tracks(rel) {
		client := s.c
		s.do(func() { _ = client.DidSave(uri) })
	}
}

// ───────── 诊断 ─────────

func (a *App) lspDiags(s *lspSess, p lsp.PublishDiagnostics) {
	key := s.root + "|" + s.spec.ID
	if a.lspH.sess[key] != s {
		return
	}
	rel := a.lspRelFromURI(p.URI)
	if rel == "" {
		return
	}
	if p.Version != nil {
		s.docsMu.Lock()
		doc := s.docs[rel]
		stale := doc != nil && *p.Version < doc.ver
		s.docsMu.Unlock()
		if stale {
			return
		}
	}
	if a.lspH.diags == nil {
		a.lspH.diags = map[string][]lsp.Diagnostic{}
	}
	if len(p.Diagnostics) == 0 {
		delete(a.lspH.diags, rel)
	} else {
		a.lspH.diags[rel] = p.Diagnostics
	}
	if state := a.lspH.wsScan[key]; state != nil && state.synced[rel] {
		a.updateWorkspaceDiagnostics(rel, p.Diagnostics)
	}
	a.lspH.gen++
	a.redraw()
}

// lspApplyDiags 把某个文件的诊断换成编辑器的波浪线(诊断集变了才重算)。
func (a *App) lspApplyDiags(tb *ideTab) {
	if tb.st == nil || tb.diagGen == a.lspH.gen+1 {
		return
	}
	tb.diagGen = a.lspH.gen + 1
	var ds []editor.Diagnostic
	for _, d := range a.lspH.diags[tb.path] {
		sp, ok1 := lspOffset(tb, d.Range.Start)
		ep, ok2 := lspOffset(tb, d.Range.End)
		if !ok1 || !ok2 {
			continue
		}
		if ep <= sp {
			ep = min(sp+1, tb.buf.Offset(editor.Pos{Line: tb.buf.LineCount() - 1, Col: len(tb.buf.Line(tb.buf.LineCount() - 1))}))
		}
		sev := editor.SeverityWarning
		switch d.Severity {
		case 1:
			sev = editor.SeverityError
		case 3:
			sev = editor.SeverityInfo
		case 4:
			sev = editor.SeverityHint
		}
		ds = append(ds, editor.Diagnostic{Start: sp, End: ep, Severity: sev, Message: d.Message, Source: d.Source})
	}
	tb.st.SetDiagnostics(tb.buf.Version(), ds)
}

// lspOffset 把 LSP 位置(UTF-16 列)换成缓冲区字节偏移。
func lspOffset(tb *ideTab, p lsp.Position) (int, bool) {
	if p.Line < 0 || p.Line >= tb.buf.LineCount() {
		return 0, false
	}
	ln := tb.buf.Line(p.Line)
	return tb.buf.Offset(editor.Pos{Line: p.Line, Col: lsp.ColFromUTF16(ln, p.Character)}), true
}

// lspPos 把缓冲区字节偏移换成 LSP 位置。
func lspPos(tb *ideTab, off int) lsp.Position {
	p := tb.buf.Pos(off)
	return lsp.Position{Line: p.Line, Character: lsp.ColToUTF16(tb.buf.Line(p.Line), p.Col)}
}

// lspCounts 全项目的错误 / 警告数(已打开 + 工作区,同文件不重复计数)。
func (a *App) lspCounts() (errs, warns int) {
	count := func(ds []lsp.Diagnostic) {
		for _, d := range ds {
			switch d.Severity {
			case 1:
				errs++
			case 2:
				warns++
			}
		}
	}
	for _, ds := range a.lspH.diags {
		count(ds)
	}
	for path, ds := range a.lspH.wsDiags {
		if _, open := a.lspH.diags[path]; open {
			continue
		}
		count(ds)
	}
	return
}

// lspReady 返回文件对应、已就绪的会话(没有则 nil)。
func (a *App) lspReadyFor(rel string) *lspSess {
	if !a.lspOn() {
		return nil
	}
	if s := a.lspFor(rel); s != nil && s.state == lspReady && s.tracks(rel) {
		return s
	}
	return nil
}

// lspJob 在会话里异步做一次请求:先等已排的同步发完,再调 work;结果经 apply 回界面线程。
func (a *App) lspJob(name string, s *lspSess, work func() func()) {
	a.bg("lsp."+name, func() func() {
		s.barrier()
		return work()
	})
}

// ───────── 请求 ─────────

// lspDefinition 转到定义:服务器答了就跳,没答案时调 fallback(本地符号索引)。
func (a *App) lspDefinition(tb *ideTab, off int, fallback func()) bool {
	s := a.lspReadyFor(tb.path)
	if s == nil {
		return false
	}
	uri := lsp.PathToURI(a.absPath(tb.path))
	pos := lspPos(tb, off)
	here := tb.path
	buffer, version := tb.buf, tb.buf.Version()
	a.lspJob("def", s, func() func() {
		locs, err := s.c.Definition(uri, pos)
		return func() {
			if a.ide.cur() != tb || tb.path != here || tb.buf != buffer || buffer.Version() != version {
				return
			}
			if err != nil || len(locs) == 0 {
				fallback()
				return
			}
			l := locs[0]
			rel, _ := a.locRel(l)
			switch {
			case rel == "":
				fallback()
			case rel == here && l.Range.Start.Line == pos.Line && l.Range.Start.Character <= pos.Character && pos.Character <= l.Range.End.Character:
				word, _, _ := wordUnder(tb, off)
				a.showRefs(word)
			default:
				a.jumpToLSP(rel, l.Range)
			}
		}
	})
	return true
}

// lspReferences 列出引用到底部「引用」分段。
func (a *App) lspReferences(tb *ideTab, off int, word string, fallback func()) bool {
	s := a.lspReadyFor(tb.path)
	if s == nil {
		return false
	}
	uri := lsp.PathToURI(a.absPath(tb.path))
	pos := lspPos(tb, off)
	paths, fs := a.lspPaths(), a.ide.fs
	opened := make(map[string]editor.Snapshot)
	for _, tab := range a.allFileTabs() {
		if isFileTab(tab) && !tab.diff && tab.buf != nil {
			opened[tab.path] = tab.buf.Snapshot()
		}
	}
	request := a.ide.refs
	a.lspJob("refs", s, func() func() {
		locs, err := s.c.References(uri, pos)
		items := paths.references(fs, opened, locs)
		return func() {
			if a.ide.fs != fs || a.ide.refs != request {
				return
			}
			st := a.ide.refs
			if st == nil || st.word != word {
				st = a.refsBeginSearch(word)
			}
			st.loading = false
			if err != nil {
				st.err = "语言服务器查找失败:" + err.Error()
				refsLog.Warn("引用查找失败", "word", word, "err", err)
				if len(items) == 0 {
					fallback()
					return
				}
			}
			if len(items) == 0 {
				fallback()
				return
			}
			a.refsFinishLocal(st, items)
		}
	})
	return true
}

func (paths lspPaths) references(fs workspace.FS, opened map[string]editor.Snapshot, locations []lsp.Location) []refItem {
	defer diag.SpanSlow("lsp", "定位引用行", 100*time.Millisecond)()
	fs = workspace.NewWithExternal(fs)
	groups := make(map[string][]lsp.Position)
	for _, location := range locations {
		if location.Range.Start.Line >= 0 {
			groups[location.URI] = append(groups[location.URI], location.Range.Start)
		}
	}
	items := make([]refItem, 0, len(locations))
	for uri, positions := range groups {
		filename, local := paths.resolve(lsp.URIToPath(uri))
		if filename == "" {
			continue
		}
		snapshot, ok := opened[filename]
		var lines []string
		if !ok {
			limit := 2 << 20
			if !local {
				limit = workspace.MaxRead
			}
			text, err := workspace.ReadLimit(fs, filename, limit)
			if err != nil {
				lspLog.Warn("读取引用文件失败", "path", filename, "原因", err)
			} else {
				lines = strings.Split(text, "\n")
			}
		}
		for _, pos := range positions {
			var text string
			if ok && pos.Line < snapshot.LineCount() {
				text = snapshot.Line(pos.Line)
			} else if pos.Line < len(lines) {
				text = lines[pos.Line]
			}
			items = append(items, refItem{path: filename, line: pos.Line, col: lsp.ColFromUTF16(text, pos.Character), text: strings.TrimSpace(text)})
		}
	}
	return items
}

// lspHover 悬停:服务器有内容就显示(Markdown),没有则 fallback。
func (a *App) lspHover(tb *ideTab, req editor.HoverRequest, start, end int, fallback func()) bool {
	s := a.lspReadyFor(tb.path)
	if s == nil {
		return false
	}
	uri := lsp.PathToURI(a.absPath(tb.path))
	pos := lspPos(tb, req.Offset)
	client, buf, ver, seq := s.c, tb.buf, tb.buf.Version(), tb.hoverSeq
	a.lspJob("hover", s, func() func() {
		text, err := client.Hover(uri, pos)
		return func() {
			if tb.hoverSeq != seq || tb.buf != buf || buf.Version() != ver || s.c != client || !a.liveCompletionServer(s) || a.ide.curOn(0) != tb && a.ide.curOn(1) != tb {
				return
			}
			text = strings.TrimSpace(text)
			if err != nil || text == "" {
				fallback()
				return
			}
			tb.st.ShowHover(start, end, "", func(c *ui.Context) {
				ui.Column(c).Width(380).MaxHeight(280).Children(func() {
					kit.VScroll(c).Key("lsp-hover").Children(func() {
						markdown.View(c, text, a.mdOptions())
					})
				})
			})
		}
	})
	return true
}

func lspKind(k int) editor.CompletionKind {
	switch k {
	case 2:
		return editor.CompletionMethod
	case 3, 4:
		return editor.CompletionFunction
	case 5, 10:
		return editor.CompletionField
	case 6:
		return editor.CompletionVariable
	case 7, 8, 13, 22, 25:
		return editor.CompletionType
	case 9:
		return editor.CompletionModule
	case 14:
		return editor.CompletionKeyword
	case 15:
		return editor.CompletionSnippet
	case 21, 20:
		return editor.CompletionConstant
	}
	return editor.CompletionText
}
