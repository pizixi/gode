package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/prefs"
	"gode/internal/projects"
)

func TestRestoreEnabled(t *testing.T) {
	app := New(Options{})
	if !app.RestoreEnabled() {
		t.Fatal("默认应开启恢复")
	}
	app.prefs.Set(pRestore, false)
	if app.RestoreEnabled() {
		t.Fatal("关闭后应不再恢复")
	}
	app.prefs.Reset(pRestore)
	app.secondary = true
	if app.RestoreEnabled() || New(Options{Demo: true}).RestoreEnabled() {
		t.Fatal("从属窗口与演示不应读写主窗口状态")
	}
}

func TestWindowStateRoundTrip(t *testing.T) {
	opts := Options{SessionHome: t.TempDir()}
	project := t.TempDir()
	for _, name := range []string{"README.md", "guide.md"} {
		if err := os.WriteFile(filepath.Join(project, name), []byte("# 示例\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	src := New(opts)
	src.SetProject(project)
	project = src.proj
	src.ide.openFile("README.md", true)
	src.ide.openFile("guide.md", true)
	src.ide.tabByPath("README.md").mdMode = mdSource
	src.ide.splitDir, src.ide.splitFrac, src.ide.paneSel = 1, 0.4, 1
	src.openSharedInPane(1, src.ide.tabByPath("guide.md"))
	src.ide.open = map[string]bool{"docs": true, "mygo": false}
	src.nav, src.ide.bottomTab = "scm", "output"
	src.SaveRuntimeState()
	dst := New(opts)
	if !dst.ApplySavedRuntime() {
		t.Fatal("未恢复窗口状态")
	}
	if dst.proj != project || dst.nav != "scm" || dst.ide.bottomTab != "output" {
		t.Fatal("项目、导航或底部面板未恢复")
	}
	if dst.ide.splitDir != 1 || dst.ide.splitFrac != 0.4 || len(dst.ide.tabs2) == 0 {
		t.Fatal("编辑器拆分未恢复")
	}
	if dst.ide.tabByPath("README.md").mdMode != mdSource || !dst.ide.open["docs"] || dst.ide.open["mygo"] {
		t.Fatal("Markdown 视图或文件树展开状态未恢复")
	}
}

func sessionProject(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "shared.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSeparateFolderSessions(t *testing.T) {
	opts := Options{SessionHome: t.TempDir()}
	first, second := sessionProject(t, "甲\nfirst\n"), sessionProject(t, "乙\nsecond\n")
	a := New(opts)
	a.SetProject(first)
	a.ide.openFile("shared.txt", true)
	a.splitEditor(2)
	a.ide.curOn(0).pinned = true
	a.ide.curOn(0).st.GoTo(editor.Pos{Line: 1, Col: 1})
	a.ide.curOn(1).st.GoTo(editor.Pos{Line: 1, Col: 2})
	a.sideOpen, a.ide.bottomOpen, a.ide.rightOpen = false, true, true
	a.nav, a.ide.bottomTab, a.ide.rightView = "scm", "output", rightViewTerminal
	a.ly.side, a.ly.panel, a.ly.rightPanel = 201, 245, 555
	a.ide.tps = []*termPanel{{label: "输出"}}
	a.addRightTerminal(&termPanel{label: "构建"})
	a.addRightTerminal(&termPanel{label: "日志"})
	a.ide.open["docs"] = true
	a.OpenRecentProject(second)
	if len(a.ide.tabs)+len(a.ide.tabs2) != 0 || a.ide.splitDir != 0 || a.ide.open["docs"] || !a.sideOpen || a.ide.bottomOpen || a.ide.rightOpen || a.ly.rightPanel != 0 {
		t.Fatal("新项目不应沿用原项目的标签、文件树和面板布局")
	}
	a.ide.openFile("shared.txt", true)
	a.nav, a.ly.side = "search", 302
	a.OpenRecentProject(filepath.Join(first, "."))
	primary, secondary := a.ide.curOn(0), a.ide.curOn(1)
	if a.nav != "scm" || a.sideOpen || !a.ide.bottomOpen || a.ide.bottomTab != "output" || a.ly.side != 201 || a.ly.panel != 245 || !a.ide.open["docs"] {
		t.Fatal("没有恢复甲项目的左栏、底部面板或文件树")
	}
	if !a.ide.rightOpen || a.ly.rightPanel != 555 || len(a.ide.rightTerms) != 2 || a.ide.rightTerm.label != "日志" || a.ide.rightTerm.t != nil {
		t.Fatal("没有恢复右侧标签，或误带入旧进程")
	}
	if a.ide.splitDir != 2 || a.ide.paneSel != 1 || primary == nil || secondary == nil || primary.buf != secondary.buf || primary.st == secondary.st || !primary.pinned || secondary.pinned {
		t.Fatal("没有恢复两组的独立标签状态及共享缓冲区")
	}
	if primary.buf == nil || primary.buf.String() != "甲\nfirst\n" || primary.reveal == nil || secondary.reveal == nil || primary.reveal[1] != 1 || secondary.reveal[1] != 2 {
		t.Fatal("文件内容或两组的光标位置错误")
	}
	a.OpenRecentProject(second)
	a.SaveRuntimeState()
	restarted := New(opts)
	if !restarted.ApplySavedRuntime() || restarted.proj != second || restarted.nav != "search" || restarted.ly.side != 302 {
		t.Fatal("重启应打开乙项目自己的文件与布局")
	}
	if tab := restarted.ide.cur(); tab == nil || tab.buf == nil || tab.buf.String() != "乙\nsecond\n" {
		t.Fatal("重启后恢复了错误的文件内容")
	}
	restarted.SetProject(first)
	if restarted.nav != "scm" || restarted.ly.rightPanel != 555 || len(restarted.ide.tabs2) != 1 {
		t.Fatal("另一个项目的记录应在重启后仍然可用")
	}
}

func TestWorkspaceSessionsDoNotSharePrimaryFolder(t *testing.T) {
	opts := Options{SessionHome: t.TempDir()}
	api, docs := sessionProject(t, "项目\n"), t.TempDir()
	registry := projects.NewMem()
	for _, id := range []string{"ws-one", "ws-two"} {
		if _, err := registry.SaveWorkspace(projects.Workspace{ID: id, Name: id, Folders: []projects.Folder{{Path: api}, {Path: docs}}}); err != nil {
			t.Fatal(err)
		}
	}
	a := New(opts)
	a.SetRegistry(registry)
	a.SetProject(api)
	a.ly.side = 219
	a.ide.openFile("shared.txt", true)
	a.ActivateWorkspace("ws-one")
	a.nav, a.ly.side, a.ide.bottomOpen = "scm", 283, true
	a.ActivateWorkspace("ws-two")
	if a.ly.side != 0 || a.ide.bottomOpen {
		t.Fatal("工作区使用同一个首目录也不应共享布局")
	}
	a.ActivateWorkspace("ws-one")
	if a.ly.side != 283 || !a.ide.bottomOpen || a.nav != "scm" {
		t.Fatal("切回工作区没有恢复原布局")
	}
	a.SaveRuntimeState()
	restarted := New(opts)
	restarted.SetRegistry(registry)
	if !restarted.ApplySavedRuntime() || restarted.activeWsID() != "ws-one" || restarted.ly.side != 283 {
		t.Fatal("重启没有恢复工作区会话")
	}
	a.leaveWorkspace()
	if a.activeWsID() != "" || a.proj != api || a.ly.side != 219 || a.ide.tabByPath("shared.txt") == nil {
		t.Fatal("离开工作区后没有恢复原单目录项目")
	}
}

func TestLegacySessionOnlyAppliesToItsFolder(t *testing.T) {
	first, second := sessionProject(t, "旧工作台"), t.TempDir()
	store := prefs.Memory()
	store.Set("layout.memIDE", 2)
	store.Set("layout.rightPanel", 570)
	opts := Options{SessionHome: t.TempDir(), Prefs: store}
	legacy, err := json.Marshal(map[string]any{
		"project": first, "nav": "search", "editorTabs": []string{"shared.txt"}, "bottomTab": "output",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(opts.SessionHome, legacyStateFile), legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	a := New(opts)
	a.SetProject(second)
	if a.ide.bottomOpen || a.ly.rightPanel != 0 || !a.sideOpen || a.nav != "files" {
		t.Fatal("无关项目不应使用旧布局")
	}
	a.SetProject(first)
	if !a.ide.bottomOpen || a.ly.rightPanel != 570 || a.sideOpen || a.nav != "search" || a.ide.cur().path != "shared.txt" {
		t.Fatal("旧项目及布局没有迁移")
	}
	store.Set(pRestore, false)
	withoutRestore := New(opts)
	if withoutRestore.ApplySavedRuntime() {
		t.Fatal("关闭恢复后不应自动打开项目")
	}
	withoutRestore.SetProject(first)
	if withoutRestore.ide.cur() != nil || withoutRestore.ide.bottomOpen {
		t.Fatal("关闭恢复后手动打开项目也不应套用旧记录")
	}
}

func TestProjectSwitchAsksBeforeDiscardingSplitEdits(t *testing.T) {
	first, second := sessionProject(t, "原文件"), t.TempDir()
	a := New(Options{})
	a.SetProject(first)
	a.splitEditor(1)
	a.openSide("shared.txt", false)
	a.ide.curOn(1).buf.Edit(editor.Edit{Text: "未保存"})
	a.SetProject(second)
	if a.proj != first || a.pd.kind != "confirm" || a.pd.ok == nil {
		t.Fatal("切换前必须确认，且不能提前替换工作区")
	}
	a.cancelProjDlg()
	if a.proj != first || !a.ide.curOn(1).dirty() {
		t.Fatal("取消切换应保留分栏和修改")
	}
}

func TestUntitledTabsSurviveWindowClose(test *testing.T) {
	opts := Options{SessionHome: test.TempDir()}
	project := sessionProject(test, "已存在的文件")
	other := test.TempDir()
	app := New(opts)
	app.SetProject(project)
	app.ide.openFile("shared.txt", true)
	app.splitEditor(2)
	blank := app.newUntitled(0)
	draft := app.newUntitled(1)
	draft.buf.Set("第一行\n第二行")
	draft.eol = eolCRLF
	draft.st.GoTo(editor.Pos{Line: 1, Col: len("第")})
	cursor := draft.st.CursorPos()
	closed := false
	app.confirmCloseWindow(func() { closed = true })
	if !closed || app.pd.leave != nil {
		test.Fatal("可恢复的草稿不应弹出另存确认，应在关闭前完成会话写入")
	}
	restarted := New(opts)
	restarted.SetProject(other)
	if restarted.ide.cur() != nil {
		test.Fatal("草稿不能出现在另一个项目")
	}
	restarted.SetProject(project)
	model := restarted.ide
	if tab := model.curOn(0); !tab.isUntitled() || tab.id != blank.id || tab.hasEdits() {
		test.Fatal("空白未命名标签应在原来的组恢复")
	}
	if tab := model.cur(); !tab.isUntitled() || model.splitDir != 2 || model.paneSel != 1 || tab.id != draft.id || tab.path != "" ||
		!tab.hasEdits() || !tab.draftRecovered || tab.buf.String() != "第一行\n第二行" || tab.eolNow() != eolCRLF || tab.st.CursorPos() != cursor {
		test.Fatal("已编辑草稿应在原组恢复为未保存标签，并保留正文、行尾和光标")
	}
	if tab := restarted.newUntitled(1); tab.title() != "Untitled-3" {
		test.Fatal("恢复后继续新建时，标题不应重复")
	}
	if _, err := os.Stat(filepath.Join(project, draft.title())); !os.IsNotExist(err) {
		test.Fatal("关闭应用不能把草稿写成项目文件")
	}
}

func TestUntitledExitWriteFailureKeepsEditorOpen(test *testing.T) {
	home := test.TempDir()
	app := New(Options{SessionHome: home})
	blocked := filepath.Join(home, "blocked")
	if err := os.WriteFile(blocked, []byte("不是目录"), 0o600); err != nil {
		test.Fatal(err)
	}
	app.sessions.writer.path = filepath.Join(blocked, sessionsFile)
	tab := app.newUntitled(0)
	tab.buf.Set("需要保留的内容")
	closed := false
	app.confirmCloseWindow(func() { closed = true })
	if closed || app.pd.exitDraft == nil || app.pd.err != untitledExitError || app.ide.cur() != tab {
		test.Fatal("写入失败必须停留在原窗口并提供重试")
	}
	app.sessions.writer.path = filepath.Join(home, sessionsFile)
	app.saveExitDrafts(app.pd.exitDraft)
	restarted := New(Options{SessionHome: home})
	if !closed || !restarted.ApplySavedRuntime() || !restarted.ide.cur().isUntitled() || restarted.ide.cur().buf.String() != tab.buf.String() {
		test.Fatal("重试成功后应允许退出，无项目会话也能恢复草稿")
	}
}

func TestUntitledExitDoesNotSuppressOtherSavePrompts(test *testing.T) {
	app := New(Options{SessionHome: test.TempDir()})
	app.SetProject(sessionProject(test, "普通文件"))
	app.ide.openFile("shared.txt", true)
	file := app.ide.cur()
	file.buf.Set("普通文件也有修改")
	draft := app.newUntitled(0)
	draft.buf.Set("未命名修改")
	closed := false
	app.confirmCloseWindow(func() { closed = true })
	if closed || app.pd.leave == nil || len(app.pd.leave.tabs) != 1 || app.pd.leave.tabs[0] != file {
		test.Fatal("仅可恢复的未命名标签免确认，普通文件仍需决定如何保存")
	}
	app.closeProjDlg()
	app.prefs.Set(pRestore, false)
	app.confirmCloseWindow(func() { closed = true })
	if closed || app.pd.leave == nil || len(app.pd.leave.tabs) != 2 || app.pd.leave.tabs[1] != draft {
		test.Fatal("关闭恢复后，退出时不能静默丢弃未命名修改")
	}
}
