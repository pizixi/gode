package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestShortcutKeysRoundTrip(t *testing.T) {
	for _, spec := range shortcutTable {
		label := spec.defaultLabel()
		if label == "" {
			continue
		}
		mods, key := parseShortcut(label)
		if key == ui.KeyUnknown {
			t.Fatalf("默认键位 %s 不可解析：%q", spec.id, label)
		}
		if gotMods, gotKey := parseShortcut(formatCombo(mods, key)); gotMods != mods || gotKey != key {
			t.Fatalf("默认键位 %s 不能往返转换：%q", spec.id, label)
		}
	}
	for _, key := range []ui.Key{ui.Key0, ui.Key9, ui.KeyF1, ui.KeyF12, ui.KeyEnd, ui.KeyDown, ui.KeyBackslash, ui.KeyPeriod} {
		if got := keyName(keyLabel(key)); got != key {
			t.Fatalf("按键 %d 转换后变成 %d", key, got)
		}
	}
}

func TestShortcutScopesAndCustomPrecedence(t *testing.T) {
	app := New(Options{})
	if conflict := app.shortcutConflict("find", "⌘ F"); conflict != "" {
		t.Fatalf("终端与编辑器查找可共用键位：%s", conflict)
	}
	if conflict := app.shortcutConflict("find", "⌘ ⇧ F"); conflict == "" {
		t.Fatal("工作台搜索与编辑器查找重叠时应提示冲突")
	}
	app.prefs.Set(prefKeyShortcut("palette"), "⌃ Tab")
	app.refreshShortcutBindings()
	if app.shortcutBindings["nextTab"].key != ui.KeyUnknown || app.shortcutBindings["palette"] != (keyBinding{mods: ui.Ctrl, key: ui.KeyTab}) {
		t.Fatal("新增的默认键位不能抢占已有的自定义命令")
	}
	app.set.recID = "duplicateSelection"
	app.recordShortcut(ui.Cmd, ui.KeyF6)
	for _, binding := range app.editorBindings {
		if binding.Command == editor.DuplicateSelection && binding.Mods == ui.Cmd && binding.Key == ui.KeyF6 {
			return
		}
	}
	t.Fatal("录制的功能键未绑定到重复选区命令")
}

func TestShortcutTabsStayInSelectedPane(t *testing.T) {
	app := New(Options{})
	app.ide.splitDir, app.ide.paneSel = 1, 1
	main := &ideTab{id: "main.go", path: "main.go"}
	first := &ideTab{id: "one.go", path: "one.go"}
	last := &ideTab{id: "two.go", path: "two.go"}
	app.ide.tabs, app.ide.active = []*ideTab{main}, main.id
	app.ide.tabs2, app.ide.active2 = []*ideTab{first, last}, last.id
	app.stepEditorTab(1)
	if app.ide.cur() != first || app.ide.sel != first.path || app.focusEditor != first || app.ide.active != main.id {
		t.Fatal("下一个标签应在当前分栏内循环并同步焦点，不影响另一组")
	}
	app.stepEditorTab(-1)
	if app.ide.cur() != last || app.ide.active != main.id {
		t.Fatal("上一个标签应在当前分栏内反向循环")
	}
}

func TestRecentTabsOrder(t *testing.T) {
	a := New(Options{Demo: true})
	a.EditorDemo("recent-tabs")
	first := a.ide.tabs[0]
	a.stepEditorTab(1)
	if a.ide.cur().path != "src/server.rs" {
		t.Fatal("第一次切换应回到最近访问的标签")
	}
	a.stepEditorTab(1)
	if a.ide.cur().path != "src/main.rs" || a.ide.tabs[0] != first {
		t.Fatal("连续切换应遵循原有访问次序，不重排标签条")
	}
	a.stepEditorTab(-1)
	if a.ide.cur().path != "src/server.rs" {
		t.Fatal("反向切换应反向遍历访问记录")
	}
}

func TestShortcutTerminalDoesNotCreateExtraSession(t *testing.T) {
	app := New(Options{})
	app.newShortcutTerminal()
	if !app.ide.bottomOpen || len(app.ide.tps) != 0 {
		t.Fatal("无项目时只应显示终端入口")
	}
	app.proj = t.TempDir()
	app.newShortcutTerminal()
	if len(app.ide.tps) != 1 {
		t.Fatal("首次新建只应创建一个终端会话")
	}
	session := app.ide.tps[0]
	app.toggleShortcutPanel("term")
	app.toggleShortcutPanel("term")
	if !app.ide.bottomOpen || len(app.ide.tps) != 1 || app.ide.tps[0] != session {
		t.Fatal("终端面板显隐不应替换已有会话")
	}
}
