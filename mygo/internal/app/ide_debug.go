package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
	"gode/internal/demo"
	"gode/internal/vcs"
	"gode/internal/workspace"
)

func (a *App) demoCompletionCandidates(session *completionSession) bool {
	if !a.runDemo || a.proj != "" || a.ws != nil || session.path != demo.CompletionPath || session.req.Prefix != "Prin" || session.buffer.Len() != len(demo.CompletionSource) || session.buffer.String() != demo.CompletionSource {
		return false
	}
	session.items, session.message = demo.CompletionItems(), ""
	return true
}

func (a *App) demoCompletion(mode string) {
	if !a.runDemo || a.proj != "" || a.ws != nil {
		return
	}
	a.screen, a.ide.paneSel = ScreenWork, 0
	a.ide.openFile(demo.CompletionPath, true)
	tab := a.ide.cur()
	if tab == nil || tab.buf == nil || tab.buf.String() != demo.CompletionSource {
		return
	}
	offset := strings.Index(demo.CompletionSource, "fmt.Prin") + len("fmt.Prin")
	tab.st.Select(offset, offset)
	a.focusEditor = tab
	session := a.beginCompletion(tab, editor.CompletionRequest{Offset: offset, Prefix: "Prin", Version: tab.buf.Version(), Explicit: true})
	switch mode {
	case "loading", "resolving":
		session.message = "正在获取补全…"
		if mode == "resolving" {
			session.message = "正在准备补全…"
		}
		session.due = a.now().Add(2 * time.Second)
		session.onDue = func() {
			if a.demoCompletionCandidates(session) && mode == "resolving" {
				a.acceptCompletion(session, 0)
			}
		}
	case "empty":
		session.message = "没有匹配的补全项"
	case "error":
		session.message, session.failed = "未能应用补全，文本未修改。", true
	default:
		a.demoCompletionCandidates(session)
	}
}

// EditorDemo 用逗号分隔的「动作:参数」直达编辑器演示状态。
func (a *App) EditorDemo(spec string) {
	for _, act := range strings.Split(spec, ",") {
		name, arg, _ := strings.Cut(act, ":")
		if name == "wsdiag" {
			a.screen = ScreenWork
			a.ide.bottomOpen, a.ide.bottomTab = true, "problems"
			a.ide.probScope = "ws"
			if arg == "" {
				arg = "scan"
			}
			a.wsDiagDemo = arg
			continue
		}
		tb := a.ide.cur()
		pos := func(s string) editor.Pos {
			var l, c int
			parts := strings.Split(s, ":")
			if len(parts) == 2 {
				l, c = atoi(parts[0]), atoi(parts[1])
			}
			return editor.Pos{Line: max(l-1, 0), Col: max(c-1, 0)}
		}
		switch name {
		case "zen":
			if a.zenLayout == nil {
				a.toggleZen()
			}
			continue
		case "recent-tabs":
			if a.runDemo {
				a.prefs.Update(map[string]any{pRecentTabs: true})
				for _, file := range []string{"src/main.rs", "src/server.rs", "src/router.rs"} {
					a.ide.openFile(file, true)
					a.ide.recordFileVisit()
				}
			}
			continue
		case "go-task":
			a.demoGoTask(arg)
			continue
		case "go-debug":
			if a.runDemo {
				a.demoGoDebug(arg)
			}
			continue
		case "inline-diff":
			if a.runDemo {
				a.ide.openFile("src/router.rs", true)
				tab := a.ide.cur()
				a.openInlineDiff(tab, 17)
				if tab.inline != nil && (arg == "loading" || arg == "error") {
					tab.inline.cancel()
					tab.inline.change = nil
					tab.inline.message = ""
					if arg == "error" {
						tab.inline.message = "无法加载差异，请重试"
					}
				}
			}
			continue
		case "wallpaper":
			a.demoWallpaper(arg)
			continue
		case "winmenu":
			a.demoWindowTitleMenu(arg)
			continue
		case "motion":
			a.openSettings("motion")
			a.openMotionCatalog()
			continue
		case "closeall":
			if arg == "welcome" && a.runDemo && a.proj == "" && a.ws == nil {
				a.switchProjectFS(workspace.NewWithExternal(workspace.NewMem("", nil)), nil, nil)
				a.SetRepo(nil)
				a.applyProjectLayout(projectLayout{})
			}
			for len(a.ide.tabs) > 0 {
				a.ide.closeTab(a.ide.tabs[0].id)
			}
			for len(a.ide.tabs2) > 0 {
				a.ide.closeTab(a.ide.tabs2[0].id)
			}
			a.ensureWorkspace()
			continue
		case "tree-nesting":
			if fs, ok := workspace.Unwrap(a.ide.fs).(*workspace.Mem); ok && a.runDemo {
				_ = fs.Write("src/main.go", "package main\nfunc main() {}\n")
				_ = fs.Write("src/main_test.go", "package main\n")
				a.prefs.Set(pFileNesting, true)
				a.ide.open["src"], a.ide.open["src/main.go"] = true, arg == "open"
				a.ide.dropLists()
			}
			continue
		case "split-tabs":
			if a.runDemo {
				a.splitEditor(1)
				if arg == "close" {
					continue
				}
				for _, file := range []string{"src/main.rs", "src/router.rs", "src/server.rs", "tests/router_test.rs", "README.md", "Cargo.toml"} {
					a.openSide(file, false)
				}
			}
			continue
		case "rename-syntax":
			a.demoRenameSyntax(arg)
			continue
		case "completion":
			a.demoCompletion(arg)
			continue
		case "tree-close":
			if a.runDemo {
				a.nav, a.sideOpen = "files", true
				a.ide.openFile("src/router.rs", true)
				if arg == "closed" {
					a.closeCurTab()
				}
			}
			continue
		case "tree-create":
			if a.runDemo && a.proj == "" && a.ws == nil && a.hasEditorProject() && !a.fo.creating() && (arg == "pending" || arg == "error" || arg == "fallback") {
				a.screen = ScreenWork
				if arg == "fallback" {
					a.ide.sel = "src/removed/old.rs"
					a.beginNewAtSelection(false)
					continue
				}
				a.beginNew("src", false)
				if arg == "pending" {
					a.fo.buf, a.fo.demoEnd = "routes.rs", a.now().Add(3*time.Second)
				} else {
					a.fo.buf = "main.rs"
					a.fo.err = opErrText(workspace.ErrExist, a.fo.buf)
				}
			}
			continue
		case "panelmax":
			a.togglePanelMax()
			continue
		case "rightpanel":
			a.demoRightPanel(arg)
			continue
		case "projectsession":
			a.demoProjectSession(arg)
			continue
		case "untitled":
			a.demoUntitled(arg)
			continue
		case "search-opened":
			if a.runDemo {
				a.OpenSearch()
				a.sr.openedOnly = true
				a.SetSearch("match_path", "find_route", true)
			}
			continue
		case "search-hit":
			if a.runDemo {
				a.OpenSearch()
				a.sr.demoJump = true
				a.SetSearch("match_path", "", false)
			}
			continue
		case "search-replace":
			a.demoSearchReplace(arg)
			continue
		case "search-range":
			if a.runDemo && arg == "invalid" {
				a.OpenSearch()
				a.sr.showGlobs, a.sr.inc = true, "{src,tests"
				a.SetSearch("match_path", "find_route", true)
			}
			continue
		case "search-ignored":
			if a.runDemo {
				a.OpenSearch()
				a.sr.showGlobs = arg != "collapsed"
				a.sr.includeIgnored = arg != "rules"
				a.SetSearch("target", "", false)
			}
			continue
		case "diff-operation":
			a.demoDiffOperation(arg)
			continue
		case "diff-load":
			a.demoDiffLoad(arg)
			continue
		case "large-text":
			a.demoLargeText(arg)
			continue
		case "file-encoding":
			a.demoFileEncoding(arg)
			continue
		case "file-save":
			const sample = "src/router.rs"
			if !a.runDemo || diskBacked(a.ide.fs, sample) {
				continue
			}
			message := map[string]string{"busy": saveBusy, "readonly": workspace.ErrReadOnly.Error(), "denied": saveDenied}[arg]
			if message != "" {
				a.ide.openFile(sample, true)
				if tab := a.ide.cur(); tab != nil && tab.buf != nil && !tab.dirty() {
					tab.buf.Edit(editor.Edit{Text: "// 演示：尚未保存的修改\n"})
				}
				a.saveFailed(sample, message)
			}
			continue
		case "file-open":
			if a.runDemo && (arg == "loading" || arg == "error") {
				const name = "src/router.rs"
				a.ide.openFile(name, true)
				target := a.ide.cur()
				if !target.hasEdits() {
					target.buf, target.st = nil, nil
					if arg == "loading" {
						a.prepareTextOpen(target)
					} else {
						target.err = "无法打开:找不到文件"
					}
				}
			}
			continue
		case "editorconfig":
			a.demoProjectRules(arg)
			continue
		case "settings-save":
			if a.runDemo && arg == "error" {
				a.openSettings("general")
				a.settingSaveWarning("偏好")
			}
			continue
		case "settings-backup":
			if a.runDemo {
				a.openSettings("general")
				switch arg {
				case "invalid":
					a.backupReadWarning(errNotSettings)
				case "save-error":
					a.settingSaveWarning("导入")
				}
			}
			continue
		case "indent":
			if value, ok := map[string]any{"auto": nil, "2": 0, "4": 1, "tab": 2, "8": 3, "error": 1}[arg]; a.runDemo && ok {
				a.prefs.Update(map[string]any{pEdIndent: value})
				a.openSettings("editor")
				a.jumpSettingRow("editor", setRow{key: pEdIndent})
				if arg == "error" {
					a.settingSaveWarning("缩进")
				}
			}
			continue
		case "scan-limit":
			if a.runDemo {
				a.openSettings("lsp")
				a.jumpSettingRow("lsp", setRow{key: pWorkspaceDiagLimit})
				switch arg {
				case "edited", "invalid":
					a.set.scanLimitText, a.set.scanLimitDirty = "800", true
					if arg == "invalid" {
						a.set.scanLimitText = "6000"
					}
				case "saved", "error":
					a.prefs.Update(map[string]any{pWorkspaceDiagLimit: 800})
					if arg == "error" {
						a.settingSaveWarning("偏好")
					}
				}
			}
			continue
		case "scrollback":
			if a.runDemo {
				a.openSettings("terminal")
				a.jumpSettingRow("terminal", setRow{key: pTermScrollback})
				switch arg {
				case "edited", "invalid":
					a.set.scrollbackText, a.set.scrollbackDirty = "2000", true
					if arg == "invalid" {
						a.set.scrollbackText = "100000"
					}
				case "saved", "error":
					a.prefs.Update(map[string]any{pTermScrollback: "2000"})
					if arg == "error" {
						a.settingSaveWarning("终端回看")
					}
				}
			}
			continue
		case "palette-loading":
			if a.runDemo {
				a.OpenPalette("router")
				a.pq.demoScanning = true
			}
			continue
		case "palette-mode":
			if a.runDemo {
				switch arg {
				case "all":
					a.openPalette()
				case "files", "files-ignored":
					a.openPaletteMode("files")
					a.pq.query, a.pq.includeIgnored = "router", arg == "files-ignored"
				case "files-line":
					a.openPaletteMode("files")
					a.pq.query = "router:18:5"
				case "symbols", "workspace-symbols":
					a.openPaletteMode("files")
					a.pq.query = "router@match"
					if arg == "workspace-symbols" {
						a.pq.query = "#normalize"
					}
				case "commands":
					a.openPaletteMode("commands")
				}
			}
			continue
		case "shortcut-scope":
			if a.runDemo {
				a.openSettings("shortcuts")
				switch arg {
				case "conflict":
					a.set.kbWarn = "与「项目内搜索」（工作台）的快捷键冲突"
				case "record":
					a.set.recID = "splitDown"
				case "save-error":
					a.shortcutSaveWarning()
				}
			}
			continue
		case "windowclose":
			if a.runDemo && arg == "confirm" {
				a.confirmCloseWindow(func() {})
			}
			continue
		case "project-options":
			if a.runDemo {
				a.bindProjectOptions()
				a.prefs.Update(map[string]any{a.projectOptions[pEdAutosave]: 1})
				a.openSettings("editor")
				a.jumpSettingRow("editor", setRow{title: "记录本地历史"})
			}
			continue
		case "format-save":
			if a.runDemo && (arg == "on" || arg == "python-off" || arg == "selected" || arg == "none" || arg == "off" || arg == "error") {
				a.openSettings("editor")
				patch := a.formatBatchPatch(arg != "selected" && arg != "none")
				patch[pFmtSave] = arg != "off"
				if arg == "python-off" {
					patch[formatTypeForFile("sample.py").prefKey()] = false
				} else if arg == "selected" {
					patch[formatTypeForFile("sample.go").prefKey()] = true
					patch[formatTypeForFile("sample.json").prefKey()] = true
				}
				a.prefs.Update(patch)
				a.jumpSettingRow("editor", setRow{title: "文件类型"})
				if arg == "error" {
					a.settingSaveWarning("格式化")
				}
			}
			continue
		case "filepreview":
			if !a.runDemo {
				continue
			}
			if arg == "off" {
				a.prefs.Set(pTreePreview, false)
				a.openSettings("editor")
				continue
			}
			const sample = "Cargo.toml"
			a.ide.openFile(sample, false)
			if tab := a.ide.tab(sample); arg == "edited" && tab != nil && tab.preview && tab.buf != nil {
				tab.buf.Edit(editor.Edit{Text: "# 演示：修改预览标签\n"})
			}
			continue
		}
		if name == "graph" {
			a.openGraph()
			if arg != "" {
				a.graphTab.sel = arg
				a.scmCommitFiles(arg)
			}
			continue
		}
		switch name {
		case "search": // search:查询:打开搜索并填入查询
			a.OpenSearch()
			a.SetSearch(arg, "", false)
			a.runSearch(true)
			continue
		case "scope": // scope:<行号>|hover:编辑器所在范围;否则多根搜索限定文件夹
			if arg == "hover" {
				a.dbgScopeHover()
				continue
			}
			if n, ok := parseScopeLineArg(arg); ok {
				a.dbgScopeLine(n)
				continue
			}
			a.setSearchScope(arg)
			a.runSearch(true)
			continue
		case "expand": // expand:<树路径>[;<树路径>…] 展开文件树里的文件夹并切到文件导航
			for _, q := range strings.Split(arg, ";") {
				a.ide.open[q] = true
			}
			a.nav, a.sideOpen = "files", true
			continue
		case "tree-sync":
			if mem, ok := workspace.Unwrap(a.ide.fs).(*workspace.Mem); a.runDemo && ok {
				const draft, published = "src/draft.rs", "src/published.rs"
				switch arg {
				case "created":
					_ = mem.Remove(published)
					_ = mem.Write(draft, "")
				case "renamed":
					_ = mem.Remove(draft)
					_ = mem.Write(published, "")
				case "deleted":
					_ = mem.Remove(draft)
					_ = mem.Remove(published)
				default:
					continue
				}
				a.nav, a.sideOpen, a.ide.open["src"] = "files", true, true
				a.ide.treeChanged(map[string]bool{"src": true})
			}
			continue
		case "newfile", "newdir": // newfile:<文件夹>:<已输入的名字> 文件树行内新建(根用空)
			dir, buf, _ := strings.Cut(arg, ":")
			a.screen = ScreenWork
			a.beginNew(dir, name == "newdir")
			a.fo.buf = buf
			continue
		case "renamef": // renamef:<树路径>:<已输入的名字> 文件树行内重命名
			p, buf, _ := strings.Cut(arg, ":")
			a.screen = ScreenWork
			a.beginRenameFile(p)
			if buf != "" {
				a.fo.buf = buf
			}
			continue
		case "discardask": // discardask:<路径> 放弃更改确认(路径留空 = 全部更改)
			a.dbgSCM()
			_, wk := a.sc.split()
			if arg != "" {
				var one []vcs.Change
				for _, c := range wk {
					if c.Path == arg {
						one = append(one, c)
					}
				}
				wk = one
			}
			a.scmDiscardAsk(wk)
			continue
		case "cmpfiles": // cmpfiles:<提交> 「与工作区比较」的文件选择
			a.dbgSCM()
			for _, cm := range a.sc.log {
				if cm.Hash == arg {
					a.scmCompareWork(cm)
				}
			}
			continue
		case "resetask": // resetask:<第几个提交,0 起> 回退到这里的确认
			a.dbgSCM()
			if i := atoi(arg); i < len(a.sc.log) {
				n, _ := a.resetInfo(a.sc.log[i])
				a.askReset(a.sc.log[i], n)
			}
			continue
		case "foerr": // 提交当前行内输入(用来到达「已存在同名」的错误态)
			a.commitFileOp()
			continue
		case "delask": // delask:<树路径> 弹出「移到废纸篓」确认框
			a.screen = ScreenWork
			a.askDelete(arg, strings.HasSuffix(arg, "/") || len(a.ide.listing(arg)) > 0)
			continue
		case "scm": // 打开源代码管理
			a.OpenSCM()
			continue
		case "syncall": // 工作区:全部同步(演示:web-dashboard 第一次失败留「重试」,docs-site 有冲突被跳过)
			a.syncAllRepos(false)
			continue
		case "repobusy": // repobusy:N:第 N 个仓库行显示转圈
			if i := atoi(arg); a.multiRoot() && i < len(a.repos) {
				a.repos[i].busy = "同步"
			}
			continue
		case "pop": // 直接打开弹层,如 layout、upd 或 notice
			a.popup = arg
			if arg == "notice" || arg == "notice-empty" {
				a.noticeInit()
				a.popup = "notice"
				if arg == "notice-empty" && a.runDemo {
					a.clearNotices()
				} else if len(a.nt.items) == 0 {
					a.noticeWarn("未安装 rust-analyzer", "语言智能暂不可用。", nil)
				}
			}
			continue
		case "upd":
			a.SeedUpdateDemo(arg, 42)
			continue
		case "wizard": // wizard / wizard:1(前进到第 2 个)/ wizard:done(全部处理完):多仓库逐个提交向导
			a.startCommitWizard()
			if a.cw != nil {
				switch arg {
				case "1":
					a.wizardNext("ok")
				case "done":
					for a.cw != nil && a.cw.finished.IsZero() {
						a.wizardNext("ok")
					}
				}
			}
			continue
		case "wizfail": // 演示:首个仓库提交失败(pre-commit)
			a.ActivateWorkspace("ws-fullstack")
			a.dbgSCM()
			if len(a.repos) > 0 {
				if mem, ok := a.repos[0].repo.(*vcs.Mem); ok {
					mem.SetFail("Commit", "pre-commit 钩子未通过", true)
				}
			}
			a.startCommitWizard()
			continue
		case "expandall": // 多仓「全部展开」SCM 模式
			a.prefs.Set(pScmExpandAll, true)
			a.OpenSCM()
			continue
		}
		if a.gitDebug(name, arg) {
			continue
		}
		if name == "conflict" {
			a.demoConflict()
			continue
		}
		if name == "diff" || name == "staged" {
			k := map[string]string{"diff": dkWork, "staged": dkStaged}[name]
			a.openDiffKind(k, arg, true)
			continue
		}
		if name == "timeline" {
			a.ide.sections["时间线"], a.ide.sections["大纲"] = true, true
			if a.runDemo && strings.HasPrefix(arg, "local") {
				a.ide.openFile("src/router.rs", true)
				a.ide.localTimeline = true
				list := a.loadHistoryList("src/router.rs")
				switch arg {
				case "local-empty":
					list.entries = nil
				case "local-loading":
					list.busy = true
				case "local-error":
					list.failed = true
				case "local-restore":
					if len(list.entries) > 0 {
						a.openHistoryEntry(list, list.entries[0], true)
					}
				}
			}
			a.nav, a.sideOpen = "files", true
			continue
		}
		if name == "open" {
			a.ide.openFile(arg, true)
			continue
		}
		if name == "pintab" { // pintab:路径1;路径2 固定多个标签(需先 open:)
			for _, p := range strings.Split(arg, ";") {
				p = strings.TrimSpace(p)
				if p == "" {
					continue
				}
				if t := a.ide.tabByPath(p); t != nil {
					a.setTabPinned(t, true)
				}
			}
			continue
		}
		if name == "openeditors" { // openeditors:展开「打开的编辑器」分区
			a.screen = ScreenWork
			a.nav, a.sideOpen = "files", true
			a.ide.sections["打开的编辑器"] = true
			continue
		}
		if name == "goto" {
			a.screen = ScreenWork
			if p, line, col, ok := parsePathLine(arg); ok {
				if p == "" {
					a.gotoLineInCurrent(line, col)
				} else {
					a.openFileAtLine(p, line, col)
				}
			}
			continue
		}
		if name == "gotoline" {
			a.screen = ScreenWork
			a.openGotoLine()
			if arg != "" {
				a.ide.gotoLn.text = arg
				a.previewGotoLine()
			}
			continue
		}
		if name == "treefilter" { // treefilter[:关键字]:展开文件树过滤条并填入关键字
			a.screen = ScreenWork
			a.ide.fltOpen, a.ide.flt = true, arg
			continue
		}
		if name == "multicursor" {
			a.screen = ScreenWork
			a.dbgMultiCursor(tb)
			continue
		}
		if name == "blockcomment" {
			a.screen = ScreenWork
			a.toggleBlockComment()
			continue
		}
		if name == "extmod" {
			a.dbgExtmod(arg)
			continue
		}
		if name == "crumb" {
			a.dbgCrumb(arg)
			continue
		}
		if name == "termrename" {
			a.screen = ScreenWork
			a.ide.bottomOpen, a.ide.bottomTab = true, "term"
			if a.proj != "" && len(a.ide.tps) == 0 {
				a.newTerm()
			}
			a.beginTermRename(a.ide.tpSel)
			continue
		}
		if name == "termtabs" {
			a.screen = ScreenWork
			n := 3
			if arg != "" {
				n = atoi(arg)
			}
			a.ensureTermTabsDemo(n)
			continue
		}
		if name == "termstate" {
			switch arg {
			case "live":
				a.screen = ScreenWork
				a.ide.bottomOpen, a.ide.bottomTab = true, "term"
				a.ide.tpc().preview = ""
			case "error", "loading", "grid", "highlights", "reflow", "commands", "sticky":
				a.screen = ScreenWork
				a.ide.bottomOpen, a.ide.bottomTab = true, "term"
				a.ide.tpc().preview = arg
			}
			continue
		}
		switch name {
		case "table-mode":
			if arg == "cell" && tb != nil && tb.viewer == "table" && tb.vw != nil {
				tb.vw.inspectFirst = true
			}
			continue
		case "md": // md:src / md:wysiwyg:当前 Markdown 标签的视图
			if tb != nil && tb.buf != nil {
				if arg == "split" {
					a.splitMarkdown(tb)
					continue
				}
				a.setMdMode(tb, arg == "src")
				if arg == "loading" && a.runDemo && isMarkdownFile(tb.path) {
					a.mdEnsure(tb).demoReady = a.now().Add(2 * time.Second)
				}
				if arg == "error" && a.runDemo && isMarkdownFile(tb.path) {
					a.mdEnsure(tb).failed = true
				}
				if a.runDemo && isMarkdownFile(tb.path) {
					switch arg {
					case "table-edit", "table-row", "table-col", "table-pasted", "table-pasting", "table-paste-error":
						a.mdEnsure(tb).tableDemo = arg
					case "table-wide", "table-empty":
						a.ide.openFile("docs/"+arg+".md", true)
						if opened := a.ide.cur(); opened != nil {
							a.setMdMode(opened, false)
						}
					case "language", "language-custom", "language-error", "language-changed":
						md := a.mdEnsure(tb)
						for _, s := range md.segs {
							if !s.code {
								continue
							}
							if arg == "language-changed" {
								a.mdSetCodeLanguage(tb, md, s, "python")
							} else {
								query := map[string]string{"language-custom": "custom-lang", "language-error": "bad name"}[arg]
								md.language = &mdLanguagePicker{segment: s, query: query}
							}
							break
						}
					case "image-loading":
						a.mdEnsure(tb).pictureReady = a.now().Add(2 * time.Second)
					case "notes-edit":
						md := a.mdEnsure(tb)
						for _, s := range md.segs {
							if s.markup {
								md.fragment = s
								break
							}
						}
					case "details-open", "details-closed":
						if reader := a.mdEnsure(tb).reader; reader != nil && reader.layout != nil {
							for _, tag := range reader.layout.details {
								tag.open = arg == "details-open"
							}
						}
					}
				}
			}
			continue
		case "wrap": // 切换自动换行
			a.toggleWrap()
			continue
		case "format": // 格式化当前文档
			a.formatDoc()
			continue
		case "mdedit": // mdedit:在所见即所得里把整篇换成给定 Markdown(用 \n 表示换行),演示「改过」状态
			if tb != nil && tb.buf != nil && isMarkdownFile(tb.path) {
				a.setMdMode(tb, false)
				md := a.mdEnsure(tb)
				if md.doc != nil {
					source := strings.ReplaceAll(arg, `\n`, "\n")
					md.doc.SetText(richtext.ParseMarkdown(mdSoftBreaks(mdStructure(source)).project(source, 0, true)))
					a.mdWrite(tb, md)
				}
			}
			continue
		case "mdkeep": // mdkeep:载入含段内换行 / 语言标注 / * 列表的样例并留在预览
			if tb != nil && tb.buf != nil && isMarkdownFile(tb.path) {
				sample := "# 快速开始\n\n第一段:设计稿先行。\n\n第二段:先改这一\n段。\n\n第三段:段内硬换行\n仍在本段。\n\n```rust\nfn main() {}\n```\n\n- 用 * 列表\n"
				tb.buf.Set(sample)
				tb.mdMode = mdWysiwyg
				tb.clearMarkdown()
				a.mdEnsure(tb)
			}
			continue
		}
		if tb == nil || tb.st == nil {
			continue
		}
		switch name {
		case "cursor":
			tb.st.GoTo(pos(arg))
		case "select":
			from, to, _ := strings.Cut(arg, "-")
			a0, b0 := pos(from), pos(to)
			tb.st.Select(tb.buf.Offset(a0), tb.buf.Offset(b0))
		case "find":
			tb.st.Find(arg)
		case "scroll":
			tb.st.SetScrollY(tb.st.LineTop(max(atoi(arg)-1, 0)))
			tb.mmAt = a.now()
		case "peek":
			a.openPeek()
		case "rename":
			switch arg {
			case "preview":
				a.requestRename("normalize", "normalize_path", true)
			case "unavailable":
				a.renameUnavailable("normalize", "normalize_path", "语言服务尚未就绪")
			default:
				a.openRename()
			}
		case "acts":
			a.openActs()
		case "refs":
			switch arg {
			case "demo":
				st := a.refsBeginSearch("normalize")
				a.refsFinishLocal(st, a.refsDemoItems("normalize"))
			case "empty":
				st := a.refsBeginSearch("NoSuchSymbol")
				a.refsFinishLocal(st, nil)
			case "fold":
				a.showRefs("normalize")
				a.refsCollapseAll()
			case "loading":
				st := a.refsBeginSearch("Count")
				st.loading = true
			case "err":
				st := a.refsBeginSearch("Count")
				st.err = "语言服务器未响应(演示错误态)"
				st.loading = false
			default:
				if strings.HasPrefix(arg, "sel:") {
					a.showRefs("normalize")
					if r := a.ide.refs; r != nil {
						n := atoi(strings.TrimPrefix(arg, "sel:"))
						r.rebuildRows()
						for i, row := range r.rows {
							if row.kind == refRowHit && row.ix == n {
								r.list.Selected = &i
								k := refItemKey(r.items[n], r.word)
								r.selKey = k
								break
							}
						}
					}
				} else if arg != "" {
					a.showRefs(arg)
				} else {
					a.showRefs(a.cursorWord())
				}
			}
		case "def":
			a.goDef()
		case "hover":
			a.hoverAt(tb, editor.HoverRequest{Offset: tb.buf.Offset(pos(arg))})
		}
	}
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// dbgSCM 调试:打开源代码管理并立刻读完仓库状态(截图要在第一帧就有数据)。
func (a *App) dbgSCM() {
	a.OpenSCM()
	if !a.sc.loaded {
		a.scmRefresh()
	}
}

func (a *App) demoRenameSyntax(mode string) {
	if !a.runDemo || a.proj != "" || a.ws != nil || (mode != "before" && mode != "after") {
		return
	}
	fs, ok := workspace.Unwrap(a.ide.fs).(*workspace.Mem)
	if !ok {
		return
	}
	if err := fs.Create("1", false); err != nil {
		a.toast = opErrText(err, "1")
		return
	}
	a.screen, a.nav, a.sideOpen, a.ide.paneSel = ScreenWork, "files", true, 0
	a.ide.dropLists()
	a.openCreatedFile("1", nil)
	tab := a.ide.cur()
	tab.st.Insert(demo.RenameSyntaxText)
	a.splitEditor(1)
	a.openSharedInPane(1, tab)
	if mode == "after" {
		a.beginRenameFile("1")
		a.fo.buf = "main.go"
		a.commitFileOp()
	}
}
