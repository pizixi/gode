package app

import (
	"context"
	"crypto/sha256"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
)

type savedTab struct {
	Path     string         `json:"path,omitempty"`
	Untitled *savedUntitled `json:"untitled,omitempty"`
	Pinned   bool           `json:"pinned,omitempty"`
	ReadOnly bool           `json:"readOnly,omitempty"`
	Paged    bool           `json:"paged,omitempty"`
	Cursor   [2]int         `json:"cursor,omitzero"`
	Markdown int8           `json:"markdown,omitempty"`
	Encoding string         `json:"encoding,omitempty"`
}

type savedEditor struct {
	Tabs   []savedTab `json:"tabs,omitempty"`
	Active string     `json:"active,omitempty"`
}

type savedTerminal struct {
	Labels []string `json:"labels,omitempty"`
	Active int      `json:"active,omitempty"`
}

type projectRuntime struct {
	Project   string        `json:"project,omitempty"`
	Workspace string        `json:"workspace,omitempty"`
	Layout    projectLayout `json:"layout"`
	Primary   savedEditor   `json:"primary,omitzero"`
	Secondary savedEditor   `json:"secondary,omitzero"`
	SplitDir  int8          `json:"splitDir,omitempty"`
	SplitFrac float32       `json:"splitFrac,omitempty"`
	Pane      int8          `json:"pane,omitempty"`
	TreeOpen  []string      `json:"treeOpen,omitempty"`
	TreeParts []string      `json:"treeParts,omitempty"`
	TreeShut  bool          `json:"treeShut,omitempty"`
	TreeSel   string        `json:"treeSel,omitempty"`
	Bottom    savedTerminal `json:"bottom,omitzero"`
	Right     savedTerminal `json:"right,omitzero"`
}

func (a *App) captureRuntime() projectRuntime {
	return a.captureRuntimeKeeping(a.recoverableUntitled())
}

func (a *App) captureRuntimeKeeping(untitled map[*ideTab]bool) projectRuntime {
	d := a.ide
	st := projectRuntime{
		Project: a.proj, Workspace: a.activeWsID(), Layout: a.captureProjectLayout(),
		Primary: captureEditor(d.tabs, d.active, untitled), TreeOpen: openKeys(d.open), TreeParts: openKeys(d.sections),
		TreeShut: d.rootShut, TreeSel: d.sel,
	}
	if d.splitDir != 0 {
		st.Secondary = captureEditor(d.tabs2, d.active2, untitled)
		st.SplitDir, st.SplitFrac, st.Pane = d.splitDir, d.splitFrac, d.paneSel
	}
	if a.proj != "" {
		st.Bottom = captureTerminals(d.tps, d.tpSel)
		st.Right = captureTerminals(d.rightTerms, slices.Index(d.rightTerms, d.rightTerm))
	}
	return st
}

func openKeys(open map[string]bool) []string {
	var keys []string
	for key, value := range open {
		if value {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}

func captureEditor(tabs []*ideTab, active string, untitled map[*ideTab]bool) savedEditor {
	var group savedEditor
	for _, tab := range tabs {
		if !untitled[tab] && (!isFileTab(tab) || tab.diff) {
			continue
		}
		saved := savedTab{Path: tab.path, Pinned: tab.pinned, ReadOnly: tab.diskRO, Paged: tab.large != nil, Markdown: tab.mdMode}
		if untitled[tab] {
			saved.Untitled = tab.captureUntitled()
		}
		if tab.encoding.legacy() {
			saved.Encoding = tab.encoding.name
		}
		if tab.reveal != nil {
			saved.Cursor = [2]int{tab.reveal[0], tab.reveal[1]}
		} else if tab.st != nil && tab.buf != nil {
			pos := tab.st.CursorPos()
			saved.Cursor = [2]int{pos.Line, pos.Col}
		}
		group.Tabs = append(group.Tabs, saved)
		if tab.id == active {
			group.Active = tab.id
		}
	}
	return group
}

func captureTerminals(tabs []*termPanel, active int) savedTerminal {
	var state savedTerminal
	for _, tab := range tabs {
		label := ""
		if tab != nil {
			label = tab.label
		}
		state.Labels = append(state.Labels, label)
	}
	if len(state.Labels) > 0 {
		state.Active = min(max(active, 0), len(state.Labels)-1)
	}
	return state
}

func openedKeys(keys []string) map[string]bool {
	open := make(map[string]bool, len(keys))
	for _, key := range keys {
		open[key] = true
	}
	return open
}

func (a *App) applyProjectRuntime(st projectRuntime) {
	d := a.ide
	a.applyProjectLayout(st.Layout)
	d.open, d.sections, d.rootShut, d.sel = openedKeys(st.TreeOpen), openedKeys(st.TreeParts), st.TreeShut, editorFilePath(st.TreeSel)
	if st.SplitDir == 1 || st.SplitDir == 2 {
		d.splitDir, d.splitFrac, d.paneSel = st.SplitDir, st.SplitFrac, min(max(st.Pane, 0), 1)
	}
	if a.proj != "" {
		for _, label := range st.Bottom.Labels {
			d.tps = append(d.tps, &termPanel{label: label})
		}
		d.tpSel = min(max(st.Bottom.Active, 0), max(len(d.tps)-1, 0))
		for _, label := range st.Right.Labels {
			d.rightTermSeq++
			d.rightTerms = append(d.rightTerms, &termPanel{label: label, rightID: d.rightTermSeq})
		}
		if len(d.rightTerms) > 0 {
			if d.rightView == "" {
				d.rightView = rightViewTerminal
			}
			d.rightTerm = d.rightTerms[min(max(st.Right.Active, 0), len(d.rightTerms)-1)]
		}
	}
	a.restoreEditorTabs(st.Primary, st.Secondary)
	if tab := d.cur(); tab != nil {
		d.revealed = tab.path
		if tab.isUntitled() && a.screen == ScreenWork {
			a.focusEditor = tab
		}
	}
	restoreLog.Info("恢复项目会话", "project", st.Project, "workspace", st.Workspace, "tabs", len(st.Primary.Tabs)+len(st.Secondary.Tabs))
}

func (a *App) restoreEditor(group savedEditor, limits *untitledBudget, untitledIDs map[string]bool) ([]*ideTab, string) {
	var tabs []*ideTab
	active := ""
	activePath := editorFilePath(group.Active)
	seen := map[string]bool{}
	for _, saved := range group.Tabs {
		p := editorFilePath(strings.TrimSpace(saved.Path))
		id := p
		if draft := saved.Untitled; draft != nil {
			id = untitledID(draft.Number)
			if draft.Number <= 0 || untitledIDs[id] || !limits.take(len(draft.Text)) {
				continue
			}
			untitledIDs[id] = true
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		var tab *ideTab
		if saved.Untitled != nil {
			tab = a.ide.restoreUntitled(saved)
		} else {
			tab = &ideTab{id: id, path: p, diskRO: saved.ReadOnly, mdMode: saved.Markdown, encoding: fileEncoding{name: saved.Encoding}}
		}
		tab.pinned = saved.Pinned
		if tab.isUntitled() {
			tab.st.GoTo(editor.Pos{Line: max(0, saved.Cursor[0]), Col: max(0, saved.Cursor[1])})
		} else if k := viewerKind(p); k != "" {
			tab.viewer, tab.vw = k, &viewerState{}
		} else if saved.Paged {
			a.openLargeText(tab)
		} else {
			tab.restoring = true
			if saved.Cursor != ([2]int{}) && (!isMarkdownFile(p) || a.mdSource(tab)) {
				line, col := saved.Cursor[0], saved.Cursor[1]
				tab.reveal = &[3]int{max(0, line), max(0, col), max(0, col)}
			}
		}
		tabs = append(tabs, tab)
		if id == activePath {
			active = id
		}
	}
	if active == "" && len(tabs) > 0 {
		active = tabs[len(tabs)-1].id
	}
	return reorderPinnedTabs(tabs), active
}

func (a *App) restoreEditorTabs(primary, secondary savedEditor) {
	d := a.ide
	var limits untitledBudget
	untitledIDs := map[string]bool{}
	d.tabs, d.active = a.restoreEditor(primary, &limits, untitledIDs)
	if d.splitDir != 0 {
		d.tabs2, d.active2 = a.restoreEditor(secondary, &limits, untitledIDs)
	}
	a.loadRestoringTabs()
}

func (a *App) loadRestoringTabs() {
	d := a.ide
	if d.restoreCancel != nil {
		d.restoreCancel()
		d.restoreCancel = nil
	}
	type request struct {
		readOnly bool
		encoding fileEncoding
	}
	requests := map[string]request{}
	for _, tab := range a.allFileTabs() {
		if tab.restoring {
			requests[tab.path] = request{readOnly: tab.diskRO, encoding: tab.encoding}
		}
	}
	if len(requests) == 0 {
		return
	}
	fs := d.fs
	ctx, cancel := context.WithCancel(context.Background())
	d.restoreCancel = cancel
	a.bg("恢复项目文件", func() func() {
		defer diag.SpanSlow("editor", "恢复项目文件", 150*time.Millisecond, "tabs", len(requests))()
		loader := ide{fs: fs}
		loaded := make(map[string]*ideTab, len(requests))
		snaps := make(map[string]diskSnap, len(requests))
		for path, req := range requests {
			if ctx.Err() != nil {
				return nil
			}
			tab := &ideTab{path: path, diskRO: req.readOnly, encoding: req.encoding}
			loader.loadText(ctx, tab)
			loaded[path] = tab
			if tab.buf != nil && diskBacked(fs, path) {
				if info, err := os.Stat(fs.Abs(path)); err == nil {
					snaps[path] = diskSnap{mod: info.ModTime(), size: info.Size()}
				}
			}
		}
		return func() {
			if ctx.Err() != nil || a.ide != d || d.fs != fs {
				return
			}
			cancel()
			d.restoreCancel = nil
			for _, tab := range a.allFileTabs() {
				file := loaded[tab.path]
				if !tab.restoring || file == nil {
					continue
				}
				tab.restoring, tab.err = false, file.err
				tab.encoding, tab.encodingIssue = file.encoding, file.encodingIssue
				tab.buf, tab.saved, tab.eol, tab.eolDisk = file.buf, file.saved, file.eol, file.eolDisk
				if tab.buf != nil {
					tab.st = &editor.State{Buffer: tab.buf, ReadOnly: tab.diskRO}
					tab.resolvePendingJump()
					if snap, ok := snaps[tab.path]; ok {
						a.setDiskSnap(tab.path, snap)
					}
				} else {
					tab.reveal = nil
				}
			}
		}
	})
}

func (a *App) demoProjectSession(mode string) {
	if !a.runDemo {
		return
	}
	a.screen = ScreenWork
	switch mode {
	case "restored":
		a.splitEditor(1)
		a.ide.bottomOpen = false
		a.ly.rightPanel = 300
		state := a.captureRuntime()
		a.switchProjectFS(a.ide.fs, a.ide.git, a.ide.headOf)
		a.applyProjectRuntime(state)
		a.demoRightPanel("tabs")
	case "confirm", "confirm-saving", "confirm-error":
		a.askProjectSwitch(func() { a.ActivateWorkspace("ws-fullstack") })
		if save := a.pd.leave; save != nil {
			switch mode {
			case "confirm-saving":
				save.running, save.demoEnd = true, time.Now().Add(3*time.Second)
			case "confirm-error":
				a.pd.err = save.tabs[0].path + " 保存失败：请检查写入权限后重试。"
			}
		}
	case "confirm-tab", "confirm-group":
		if mode == "confirm-group" {
			a.splitEditor(1)
		}
	case "draft", "draft-conflict":
		if tab := a.ide.cur(); tab != nil && tab.buf != nil {
			base := sha256.Sum256([]byte(tab.saved))
			if mode == "draft-conflict" {
				base = sha256.Sum256([]byte("磁盘上的旧版本"))
			}
			a.applyDraft(tab, draftText{Path: tab.path, Text: "// 演示：恢复的草稿\n" + tab.saved, Base: base, EOL: tab.eolNow(), DiskEOL: tab.eolSaved()})
		}
		for _, tab := range a.ide.tabs {
			if tab.hasEdits() {
				if mode == "confirm-tab" {
					a.askCloseEditorTab(tab)
				} else {
					a.closePane(0)
				}
				break
			}
		}
	case "loading", "missing":
		if tab := a.ide.cur(); tab != nil {
			tab.buf, tab.st, tab.err, tab.restoring = nil, nil, "", mode == "loading"
			if mode == "missing" {
				tab.err = "无法打开:找不到文件"
			}
		}
	case "save-error":
		a.sessionSaveWarning()
	case "off":
		a.prefs.Set(pRestore, false)
		a.openSettings("general")
	}
}
