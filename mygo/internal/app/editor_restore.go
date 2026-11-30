package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gode/internal/diag"
)

var restoreLog = diag.L("editor.restore")

const (
	pRestore      = "general.restore"
	lastStateFile = "last-editor.json"
)

// lastRuntime 关闭时落盘的运行状态(仅 general.restore 开启时读写)。
type lastRuntime struct {
	Project    string   `json:"project,omitempty"`
	Workspace  string   `json:"workspace,omitempty"`
	Nav        string   `json:"nav,omitempty"`
	EditorTabs []string `json:"editorTabs,omitempty"`
	PinnedTabs []string `json:"pinnedTabs,omitempty"`
	ActiveTab  string   `json:"activeTab,omitempty"`
	BottomTab  string   `json:"bottomTab,omitempty"`

	// 编辑器拆分、光标位置、Markdown 视图、文件树和终端标签。
	SplitDir  int8              `json:"splitDir,omitempty"`
	SplitFrac float32           `json:"splitFrac,omitempty"`
	Tabs2     []string          `json:"tabs2,omitempty"`
	Active2   string            `json:"active2,omitempty"`
	PaneSel   int8              `json:"paneSel,omitempty"`
	Cursors   map[string][2]int `json:"cursors,omitempty"` // 路径 → 行、列(0 起)
	MdMode    map[string]int8   `json:"mdMode,omitempty"`  // 路径 → Markdown 视图(手动选的)
	TreeOpen  []string          `json:"treeOpen,omitempty"`
	TermCount int               `json:"termCount,omitempty"`
	TermSel   int               `json:"termSel,omitempty"`
}

func lastStatePath() string {
	return filepath.Join(diag.Home(), lastStateFile)
}

// RestoreEnabled 是否恢复上次编辑器与布局。
func (a *App) RestoreEnabled() bool {
	if a == nil || a.prefs == nil || a.secondary || a.runDemo {
		return false
	}
	return a.prefs.Bool(pRestore, true)
}

// SaveRuntimeState 保存项目、导航与编辑器标签。
func (a *App) SaveRuntimeState() {
	if !a.RestoreEnabled() {
		return
	}
	st := lastRuntime{
		Project:   a.proj,
		Nav:       a.nav,
		BottomTab: a.ide.bottomTab,
	}
	if a.ws != nil {
		st.Workspace = a.ws.ID
	}
	st.Cursors, st.MdMode = map[string][2]int{}, map[string]int8{}
	collect := func(tabs []*ideTab) (paths []string) {
		for _, tb := range tabs {
			if tb == nil || tb.virt != "" || tb.diff {
				continue
			}
			p := strings.TrimSpace(tb.path)
			if p == "" {
				continue
			}
			paths = append(paths, p)
			if tb.st != nil && tb.buf != nil { // 没画过的标签没有编辑器状态,光标无从谈起
				pos := tb.st.CursorPos()
				st.Cursors[p] = [2]int{pos.Line, pos.Col}
			}
			if tb.mdMode != 0 {
				st.MdMode[p] = tb.mdMode
			}
		}
		return
	}
	st.EditorTabs = collect(a.ide.tabs)
	for _, tb := range a.ide.tabs {
		if tb != nil && tb.pinned && isFileTab(tb) {
			st.PinnedTabs = append(st.PinnedTabs, tb.path)
		}
	}
	for _, tb := range a.ide.tabs2 {
		if tb != nil && tb.pinned && isFileTab(tb) {
			st.PinnedTabs = append(st.PinnedTabs, tb.path)
		}
	}
	if t := a.ide.tab(a.ide.active); t != nil && t.virt == "" && !t.diff {
		st.ActiveTab = t.path
	}
	if a.ide.splitDir != 0 {
		st.SplitDir, st.SplitFrac, st.PaneSel = a.ide.splitDir, a.ide.splitFrac, a.ide.paneSel
		st.Tabs2 = collect(a.ide.tabs2)
		for _, tb := range a.ide.tabs2 {
			if tb != nil && tb.id == a.ide.active2 {
				st.Active2 = tb.path
			}
		}
	}
	for p, on := range a.ide.open {
		if on {
			st.TreeOpen = append(st.TreeOpen, p)
		}
	}
	started := 0
	for _, tp := range a.ide.tps {
		if tp != nil && tp.t != nil {
			started++
		}
	}
	st.TermCount, st.TermSel = started, a.ide.tpSel // 只记「真起过 shell」的标签数;进程本身不能恢复,下次显示时各起一个新的
	restoreLog.Debug("保存编辑状态", "project", st.Project, "tabs", len(st.EditorTabs))
	end := diag.SpanSlow("editor", "保存编辑状态", 100*time.Millisecond)
	defer end()
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		restoreLog.Warn("序列化编辑状态失败", "err", err)
		return
	}
	path := lastStatePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		restoreLog.Warn("创建目录失败", "err", err)
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		restoreLog.Warn("写入编辑状态失败", "err", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		restoreLog.Warn("落盘编辑状态失败", "err", err)
	}
}

// ApplySavedRuntime 启动时恢复工作区、导航与编辑器标签。
func (a *App) ApplySavedRuntime() bool {
	if !a.RestoreEnabled() {
		return false
	}
	b, err := os.ReadFile(lastStatePath())
	if err != nil {
		if !os.IsNotExist(err) {
			restoreLog.Warn("读取编辑状态失败", "err", err)
		}
		return false
	}
	var st lastRuntime
	if err := json.Unmarshal(b, &st); err != nil {
		restoreLog.Warn("编辑状态损坏", "err", err)
		return false
	}
	switch st.Nav {
	case "files", "search", "scm":
		a.nav = st.Nav
	}
	switch st.BottomTab {
	case "term", "problems", "output":
		a.ide.bottomTab = st.BottomTab
	}
	if st.Workspace != "" && a.reg != nil {
		if w, ok := a.reg.Workspace(st.Workspace); ok {
			a.ActivateWorkspace(w.ID)
		}
	}
	if a.ws == nil && st.Project != "" {
		if info, err := os.Stat(st.Project); err != nil || !info.IsDir() {
			return false
		}
		a.SetProject(st.Project)
	}
	pinned := map[string]bool{}
	for _, p := range st.PinnedTabs {
		pinned[p] = true
	}
	a.ide.noReveal = true // 恢复上次的标签不展开工作区,尊重记住的开合
	defer func() { a.ide.noReveal = false }()
	for _, p := range st.EditorTabs {
		a.ide.openFile(p, true)
		if pinned[p] {
			if t := a.ide.tabByPath(p); t != nil {
				t.pinned = true
			}
		}
	}
	a.ide.tabs = reorderPinnedTabs(a.ide.tabs)
	if st.ActiveTab != "" {
		if t := a.ide.tabByPath(st.ActiveTab); t != nil {
			a.ide.active = t.id
		}
	}
	a.applySavedWindowState(st)
	restoreLog.Info("恢复编辑状态", "tabs", len(st.EditorTabs))
	return true
}

// applySavedWindowState 恢复拆分、光标、Markdown 视图、文件树和终端标签。
func (a *App) applySavedWindowState(st lastRuntime) {
	d := a.ide
	for p, m := range st.MdMode {
		if t := d.tabByPath(p); t != nil {
			t.mdMode = m
		}
	}
	for p, lc := range st.Cursors { // Markdown 标签带 reveal 会被强制切源码,所以只恢复非 Markdown 文件的光标
		if t := d.tabByPath(p); t != nil && t.buf != nil && !isMarkdownFile(p) {
			t.reveal = &[3]int{lc[0], lc[1], lc[1]}
		}
	}
	if st.SplitDir != 0 && len(st.Tabs2) > 0 {
		d.splitDir, d.splitFrac, d.paneSel = st.SplitDir, st.SplitFrac, 0
		for _, p := range st.Tabs2 {
			if t := d.tabByPath(p); t != nil && t.buf != nil {
				a.openSharedInPane(1, t) // 同一文件两组共享缓冲区
			} else {
				d.addTabTo(1, a.mkFileTab(p, false))
			}
		}
		for _, t := range d.tabs2 {
			if t.path == st.Active2 {
				d.active2 = t.id
			}
		}
		if d.active2 == "" && len(d.tabs2) > 0 {
			d.active2 = d.tabs2[0].id
		}
		d.paneSel = st.PaneSel
	}
	if len(st.TreeOpen) > 0 {
		if d.open == nil {
			d.open = map[string]bool{}
		}
		for _, p := range st.TreeOpen {
			d.open[p] = true
		}
	}
	if st.TermCount > 1 {
		for len(d.tps) < min(st.TermCount, 32) {
			d.tps = append(d.tps, &termPanel{})
		}
		d.tpSel = min(max(st.TermSel, 0), len(d.tps)-1)
	}
}

func (a *App) runtimeSig() string {
	var signature strings.Builder
	for _, value := range []string{a.proj, a.activeWsID(), a.nav, a.ide.bottomTab, a.ide.active, a.ide.active2, strconv.Itoa(int(a.ide.splitDir)), strconv.Itoa(a.ide.tpSel), strconv.Itoa(len(a.ide.tps))} {
		signature.WriteString(value)
		signature.WriteByte(0)
	}
	for _, tabs := range [][]*ideTab{a.ide.tabs, a.ide.tabs2} {
		for _, tab := range tabs {
			if isFileTab(tab) {
				signature.WriteString(tab.path)
				signature.WriteByte(0)
			}
		}
		signature.WriteByte(0)
	}
	return signature.String()
}
