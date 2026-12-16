package app

import (
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/kit"
	"gode/internal/theme"
)

// shortcutSpec 是一条可录制的快捷键。
type shortcutSpec struct {
	id, title, group, def, macDef string
	command                       editor.Command
	application, newDefault       bool
}

var shortcutTable = []shortcutSpec{
	{id: "palette", title: "命令面板", group: "全局", def: "⌘ K"},
	{id: "findFile", title: "快速打开文件", group: "全局", def: "⌘ P"},
	{id: "runCommand", title: "执行命令", group: "全局", def: "⇧ ⌘ P"},
	{id: "newWin", title: "新窗口", group: "全局", def: "⇧ ⌘ N"},
	{id: "settings", title: "设置", group: "全局", def: "⌘ ,"},
	{id: "nav", title: "显示 / 隐藏导航栏", group: "工作台", def: "⌘ B"},
	{id: "goFiles", title: "导航栏 · 文件", group: "工作台", def: "⌘ 2"},
	{id: "goSearch", title: "导航栏 · 搜索", group: "工作台", def: "⌘ 3"},
	{id: "goScm", title: "导航栏 · 源代码管理", group: "工作台", def: "⌘ 4"},
	{id: "panel", title: "底部面板", group: "工作台", def: "⌘ J"},
	{id: "panelMax", title: "最大化 / 还原底部面板", group: "工作台", def: "⌘ ⇧ J"},
	{id: "rightPanel", title: "切换右侧面板", group: "工作台", def: "⌘ ⌥ B"},
	{id: "problems", title: "显示 / 隐藏问题面板", group: "工作台", def: "⌘ ⇧ M", newDefault: true},
	{id: "scm", title: "源代码管理", group: "工作台", def: "⌃ ⇧ G"},
	{id: "search", title: "项目内搜索", group: "工作台", def: "⇧ ⌘ F"},
	{id: "projectReplace", title: "项目内替换", group: "工作台", def: "⌘ ⇧ H", newDefault: true},
	{id: "nextTab", title: "下一个标签", group: "编辑器", def: "⌃ Tab", newDefault: true},
	{id: "prevTab", title: "上一个标签", group: "编辑器", def: "⌃ ⇧ Tab", newDefault: true},
	{id: "splitRight", title: "向右拆分", group: "编辑器", def: "⌘ \\"},
	{id: "splitDown", title: "向下拆分", group: "编辑器", def: "⌘ ⌥ \\", newDefault: true},
	{id: "reopenTab", title: "重新打开已关闭标签", group: "编辑器", def: "⇧ ⌘ T"},
	{id: "find", title: "当前文件查找", group: "编辑器", def: "⌘ F", command: editor.Find},
	{id: "replaceFile", title: "当前文件替换", group: "编辑器", def: "⌘ H", macDef: "⌘ ⌥ F", command: editor.FindReplace},
	{id: "symbols", title: "转到符号", group: "编辑器", def: "⇧ ⌘ O"},
	{id: "save", title: "保存", group: "编辑器", def: "⌘ S"},
	{id: "comment", title: "行注释", group: "编辑器", def: "⌘ /", command: editor.ToggleComment},
	{id: "format", title: "格式化文档", group: "编辑器", def: "⇧ ⌥ F"},
	{id: "codeAction", title: "源代码操作", group: "编辑器", def: "⌘ ."},
	{id: "goDef", title: "转到定义", group: "编辑器", def: "F12", command: editor.GoToDefinition, application: true},
	{id: "findRefs", title: "查找所有引用", group: "编辑器", def: "⇧ F12"},
	{id: "goDebug", title: "Go 调试或继续", group: "编辑器", def: "F5", newDefault: true},
	{id: "goBreakpoint", title: "切换 Go 断点", group: "编辑器", def: "F9", newDefault: true},
	{id: "wrap", title: "切换自动换行", group: "编辑器", def: "⌥ Z", command: editor.ToggleSoftWrap, application: true},
	{id: "gotoLine", title: "转到行", group: "编辑器", def: "⌃ G", command: editor.GoToLine, application: true},
	{id: "blockComment", title: "块注释", group: "编辑器", def: "⌥ ⇧ A", command: editor.ToggleBlockComment, application: true},
	{id: "selectLine", title: "选中当前行", group: "编辑器", def: "⌘ L", command: editor.SelectLine},
	{id: "moveLinesUp", title: "向上移动行", group: "编辑器", def: "⌥ ↑", command: editor.MoveLinesUp},
	{id: "moveLinesDown", title: "向下移动行", group: "编辑器", def: "⌥ ↓", command: editor.MoveLinesDown},
	{id: "duplicateLinesUp", title: "向上复制行", group: "编辑器", def: "⌥ ⇧ ↑", command: editor.DuplicateLinesUp},
	{id: "duplicateLinesDown", title: "向下复制行", group: "编辑器", def: "⌥ ⇧ ↓", command: editor.DuplicateLinesDown},
	{id: "duplicateSelection", title: "重复选区或当前行", group: "编辑器", def: "⌘ ⇧ D", command: editor.DuplicateSelection, newDefault: true},
	{id: "deleteLine", title: "删除当前行", group: "编辑器", def: "⌘ ⇧ K", command: editor.DeleteLine},
	{id: "newlineAbove", title: "在上方插入空行", group: "编辑器", def: "⌘ ⇧ ⏎", command: editor.NewlineAbove},
	{id: "newlineBelow", title: "在下方插入空行", group: "编辑器", def: "⌘ ⏎", command: editor.NewlineBelow},
	{id: "indent", title: "增加缩进", group: "编辑器", def: "⌘ ]", command: editor.Indent},
	{id: "outdent", title: "减少缩进", group: "编辑器", def: "⌘ [", command: editor.Outdent},
	{id: "fold", title: "折叠当前块", group: "编辑器", def: "⌘ ⇧ [", macDef: "⌘ ⌥ [", command: editor.Fold},
	{id: "unfold", title: "展开当前块", group: "编辑器", def: "⌘ ⇧ ]", macDef: "⌘ ⌥ ]", command: editor.Unfold},
	{id: "selectNext", title: "添加下一个匹配", group: "编辑器", def: "⌘ D", command: editor.SelectNext},
	{id: "selectAllMatches", title: "选中所有匹配", group: "编辑器", def: "⇧ ⌘ L", command: editor.SelectAllMatches},
	{id: "cursorAbove", title: "在上方添加光标", group: "编辑器", def: "⌘ ⌥ ↑", command: editor.AddCursorAbove},
	{id: "cursorBelow", title: "在下方添加光标", group: "编辑器", def: "⌘ ⌥ ↓", command: editor.AddCursorBelow},
	{id: "cursorLineEnds", title: "在所选行末添加光标", group: "编辑器", def: "⌥ ⇧ I"},
	{id: "toggleTerminal", title: "显示 / 隐藏底部终端", group: "终端", def: "⌃ `", newDefault: true},
	{id: "newTerminal", title: "新建底部终端", group: "终端", def: "⌃ ⇧ `", newDefault: true},
	{id: "termFind", title: "终端查找", group: "终端", def: "⌘ F"},
	{id: "termClear", title: "终端清屏", group: "终端", macDef: "⌘ K"},
}

func prefKeyShortcut(id string) string { return "shortcuts." + id }

func (sp shortcutSpec) defaultLabel() string {
	if runtime.GOOS == "darwin" && sp.macDef != "" {
		return sp.macDef
	}
	return sp.def
}

var namedShortcutKeys = [...]struct {
	key   ui.Key
	label string
}{
	{ui.KeyTab, "Tab"}, {ui.KeyEscape, "Esc"}, {ui.KeyEnter, "⏎"}, {ui.KeySpace, "Space"},
	{ui.KeyBackspace, "Backspace"}, {ui.KeyDelete, "Delete"}, {ui.KeyInsert, "Insert"},
	{ui.KeyHome, "Home"}, {ui.KeyEnd, "End"}, {ui.KeyPageUp, "PageUp"}, {ui.KeyPageDown, "PageDown"},
	{ui.KeyUp, "↑"}, {ui.KeyDown, "↓"}, {ui.KeyLeft, "←"}, {ui.KeyRight, "→"},
	{ui.KeyMinus, "-"}, {ui.KeyEqual, "="}, {ui.KeyComma, ","}, {ui.KeyPeriod, "."},
	{ui.KeySlash, "/"}, {ui.KeySemicolon, ";"}, {ui.KeyQuote, "'"}, {ui.KeyBracketLeft, "["},
	{ui.KeyBracketRight, "]"}, {ui.KeyBackslash, "\\"}, {ui.KeyBackquote, "`"},
}

func keyName(s string) ui.Key {
	if len(s) == 1 {
		ch := s[0]
		switch {
		case ch >= 'A' && ch <= 'Z':
			return ui.KeyA + ui.Key(ch-'A')
		case ch >= 'a' && ch <= 'z':
			return ui.KeyA + ui.Key(ch-'a')
		case ch >= '0' && ch <= '9':
			return ui.Key0 + ui.Key(ch-'0')
		}
	}
	if len(s) > 1 && (s[0] == 'F' || s[0] == 'f') {
		if number, err := strconv.Atoi(s[1:]); err == nil && number >= 1 && number <= 12 {
			return ui.KeyF1 + ui.Key(number-1)
		}
	}
	switch {
	case strings.EqualFold(s, "Escape"):
		return ui.KeyEscape
	case strings.EqualFold(s, "Enter"), strings.EqualFold(s, "Return"):
		return ui.KeyEnter
	}
	for _, named := range namedShortcutKeys {
		if strings.EqualFold(s, named.label) {
			return named.key
		}
	}
	return ui.KeyUnknown
}

func formatCombo(mods ui.Modifiers, key ui.Key) string {
	var parts []string
	if mods&ui.Cmd != 0 {
		parts = append(parts, "⌘")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "⇧")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "⌥")
	}
	if mods&ui.Ctrl != 0 && ui.Cmd != ui.Ctrl {
		parts = append(parts, "⌃")
	}
	parts = append(parts, keyLabel(key))
	return strings.Join(parts, " ")
}

func keyLabel(key ui.Key) string {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('A' + key - ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		return string(rune('0' + key - ui.Key0))
	case key >= ui.KeyF1 && key <= ui.KeyF12:
		return "F" + strconv.Itoa(int(key-ui.KeyF1)+1)
	}
	for _, named := range namedShortcutKeys {
		if key == named.key {
			return named.label
		}
	}
	return ""
}

type shortcutScope uint8

const (
	shortcutInEditor shortcutScope = 1 << iota
	shortcutInTerminal
	shortcutElsewhere
)

func (s shortcutSpec) scope() shortcutScope {
	switch s.id {
	case "toggleTerminal", "newTerminal":
		return shortcutInEditor | shortcutInTerminal | shortcutElsewhere
	case "reopenTab", "projectReplace", "problems":
		return shortcutInEditor | shortcutElsewhere
	}
	if s.group == "终端" {
		return shortcutInTerminal
	}
	if s.group == "编辑器" && s.id != "save" && s.id != "wrap" {
		return shortcutInEditor
	}
	return shortcutInEditor | shortcutInTerminal | shortcutElsewhere
}

var defaultEditorShortcuts = sync.OnceValue(editor.DefaultBindings)

func shortcutReserved(scope shortcutScope, binding keyBinding) bool {
	if binding.key == ui.KeyF10 || binding.key == ui.KeyF11 || binding.mods == ui.Alt && binding.key == ui.KeyF4 {
		return true
	}
	if binding.mods == 0 && binding.key == ui.KeyF2 || binding.mods == ui.Alt && binding.key == ui.KeyF12 ||
		binding.key == ui.KeyMinus && (binding.mods == ui.Ctrl || binding.mods == ui.Ctrl|ui.Shift) ||
		binding.mods == ui.Cmd|ui.Shift && binding.key == ui.KeyEqual {
		return true
	}
	if binding.mods == ui.Cmd {
		switch binding.key {
		case ui.KeyA, ui.KeyC, ui.KeyV, ui.KeyX, ui.KeyZ, ui.KeyY, ui.KeyW, ui.KeyO, ui.KeyQ, ui.Key0, ui.KeyEqual, ui.KeyMinus:
			return true
		}
	}
	if binding.mods == ui.Cmd|ui.Shift && (binding.key == ui.KeyZ || binding.key == ui.KeyN) {
		return true
	}
	if scope&shortcutInTerminal != 0 && (binding.mods == ui.Ctrl || binding.mods == ui.Ctrl|ui.Shift) {
		return binding.key == ui.KeyC || binding.key == ui.KeyV
	}
	return false
}

func (a *App) shortcutConflict(id, combo string) string {
	mods, key := parseShortcut(combo)
	if key == ui.KeyUnknown {
		return ""
	}
	binding := keyBinding{mods: mods, key: key}
	var scope shortcutScope
	for _, spec := range shortcutTable {
		if spec.id == id {
			scope = spec.scope()
			break
		}
	}
	if shortcutReserved(scope, binding) {
		return "「系统或基础编辑操作」"
	}
	for _, sp := range shortcutTable {
		if sp.id == id || scope&sp.scope() == 0 {
			continue
		}
		if binding == a.shortcutBindings[sp.id] {
			return "「" + sp.title + "」（" + sp.group + "）"
		}
		if scope&sp.scope()&shortcutInEditor == 0 || sp.command == editor.NoCommand {
			continue
		}
		if _, customKey := parseShortcut(a.prefs.Str(prefKeyShortcut(sp.id), "")); customKey == ui.KeyUnknown {
			for _, original := range defaultEditorShortcuts() {
				if original.Command == sp.command && original.ThenKey == ui.KeyUnknown && original.Mods == mods && original.Key == key {
					return "「" + sp.title + "」（" + sp.group + "）"
				}
			}
		}
	}
	return ""
}

// recordShortcut 结束录制并写入偏好。
func (a *App) recordShortcut(mods ui.Modifiers, key ui.Key) {
	id := a.set.recID
	if id == "" || key == ui.KeyUnknown {
		return
	}
	combo := formatCombo(mods, key)
	if other := a.shortcutConflict(id, combo); other != "" {
		a.set.kbWarn = "与" + other + "的快捷键冲突"
		a.set.recID = ""
		return
	}
	if a.prefs.Update(map[string]any{prefKeyShortcut(id): combo}) {
		a.set.kbRev++
		a.saveShortcuts()
	}
	a.refreshShortcutBindings()
	a.set.kbWarn = ""
	a.set.recID = ""
	setLog.Info("快捷键已录制", "id", id, "combo", combo)
}

func parseShortcut(label string) (mods ui.Modifiers, key ui.Key) {
	for p := range strings.FieldsSeq(label) {
		switch p {
		case "⌘", "Cmd":
			mods |= ui.Cmd
		case "⇧", "Shift":
			mods |= ui.Shift
		case "⌥", "Alt", "Option":
			mods |= ui.Alt
		case "⌃", "Ctrl", "Control":
			mods |= ui.Ctrl
		default:
			if key != ui.KeyUnknown {
				return 0, ui.KeyUnknown
			}
			key = keyName(p)
			if key == ui.KeyUnknown {
				return 0, ui.KeyUnknown
			}
		}
	}
	return mods, key
}

func (a *App) shortcutLabel(id string) string {
	binding := a.shortcutBindings[id]
	if binding.key == ui.KeyUnknown {
		return ""
	}
	return formatCombo(binding.mods, binding.key)
}

func (a *App) shortcutDisplay(id string) string {
	binding := a.shortcutBindings[id]
	mods, key := binding.mods, binding.key
	if key == ui.KeyUnknown {
		return ""
	}
	if runtime.GOOS == "darwin" {
		return strings.ReplaceAll(formatCombo(mods, key), " ", "")
	}
	var parts []string
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	return strings.Join(append(parts, keyLabel(key)), "+")
}

func (a *App) shortcutTip(label, id string) string {
	if display := a.shortcutDisplay(id); display != "" {
		return label + " " + display
	}
	return label
}

type keyBinding struct {
	mods ui.Modifiers
	key  ui.Key
}

func (k keyBinding) matches(e ui.InputEvent) bool {
	return k.key != ui.KeyUnknown && e.Key == k.key && e.Mods == k.mods
}

func (a *App) refreshShortcutBindings() {
	custom := make(map[string]keyBinding)
	for _, sp := range shortcutTable {
		if mods, key := parseShortcut(a.prefs.Str(prefKeyShortcut(sp.id), "")); key != ui.KeyUnknown {
			custom[sp.id] = keyBinding{mods: mods, key: key}
		}
	}
	bindings := make(map[string]keyBinding, len(shortcutTable))
	var assigned, masked []editor.Binding
	for _, sp := range shortcutTable {
		binding, customized := custom[sp.id]
		if !customized {
			mods, key := parseShortcut(sp.defaultLabel())
			binding = keyBinding{mods: mods, key: key}
			if sp.newDefault && len(custom) != 0 {
				for _, other := range shortcutTable {
					if binding == custom[other.id] && sp.scope()&other.scope() != 0 {
						binding = keyBinding{}
						break
					}
				}
			}
		}
		bindings[sp.id] = binding
		if binding.key == ui.KeyUnknown || sp.command == editor.NoCommand {
			continue
		}
		if !sp.application && (customized || sp.newDefault) {
			assigned = append(assigned, editor.Binding{Mods: binding.mods, Key: binding.key, Command: sp.command})
		}
		if customized {
			for _, original := range defaultEditorShortcuts() {
				if original.Command == sp.command {
					original.Command = editor.NoCommand
					masked = append(masked, original)
				}
			}
		}
	}
	a.shortcutBindings, a.editorBindings = bindings, append(assigned, masked...)
	a.rightPanelBinding, a.termFindBinding, a.termClearBinding = bindings["rightPanel"], bindings["termFind"], bindings["termClear"]
}

func (a *App) shortcutHit(c *ui.Context, id string) bool {
	binding := a.shortcutBindings[id]
	return binding.key != ui.KeyUnknown && c.Shortcut(binding.mods, binding.key)
}

func (a *App) cancelShortcutRecording() { a.set.recID, a.set.kbWarn = "", "" }

func (a *App) captureShortcutInput(event ui.InputEvent) bool {
	if event.Kind != ui.InputKeyDown {
		return false
	}
	if event.Repeat || event.Key == ui.KeyUnknown {
		return true
	}
	if event.Key == ui.KeyEscape && event.Mods == 0 {
		a.cancelShortcutRecording()
		return true
	}
	modifiers := ui.Cmd | ui.Ctrl | ui.Alt
	if keyLabel(event.Key) == "" || event.Mods & ^(modifiers|ui.Shift) != 0 ||
		(event.Mods&modifiers == 0 && (event.Key < ui.KeyF1 || event.Key > ui.KeyF12)) {
		a.set.kbWarn = "请使用修饰键加按键，或直接使用功能键"
		return true
	}
	a.recordShortcut(event.Mods, event.Key)
	return true
}

// shortcutRecordCapture 录制层:挂在设置页根上捕获下一步按键。
func (a *App) shortcutRecordCapture(c *ui.Context) {
	if a.set.recID == "" {
		return
	}
	capture := ui.Row(c.Key("shortcut-record-" + a.set.recID)).Focusable().AutoFocus()
	if !capture.FocusWithin() {
		a.cancelShortcutRecording()
		return
	}
	capture.HandleInput(a.captureShortcutInput).Gap(8).Padding(8, 12).Margin(0, 0, 8, 0).Background(a.tk.WarnSoft).Radius(a.tk.RSm()).Children(func() {
		ui.Text(c, "正在录制快捷键：按下新快捷键，或按 Esc 取消。").FontSize(theme.FsCap).TextColor(a.tk.Warn).Grow(1)
		kit.Btn(c, "取消", kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(a.cancelShortcutRecording)
	})
}

func (a *App) resetShortcuts() {
	patch := make(map[string]any, len(shortcutTable))
	for _, sp := range shortcutTable {
		patch[prefKeyShortcut(sp.id)] = nil
	}
	if a.prefs.Update(patch) {
		a.set.kbRev++
		a.saveShortcuts()
	}
	a.refreshShortcutBindings()
	a.cancelShortcutRecording()
	setLog.Info("已恢复默认快捷键")
}

func (a *App) saveShortcuts() {
	if !a.persistPrefs() {
		return
	}
	if a.settingSave.afterSave != nil {
		a.settingSave.revision++
	}
	store, revision := a.prefs, a.set.kbRev
	a.bg("保存快捷键", func() func() {
		err := store.Save()
		return func() {
			if err == nil {
				a.set.kbSaved = max(a.set.kbSaved, revision)
			} else if revision == a.set.kbRev && revision > a.set.kbSaved {
				a.shortcutSaveWarning()
			}
		}
	})
}

func (a *App) shortcutSaveWarning() {
	a.noticeWarn("快捷键未保存", "请检查设置目录权限后重试。", []noticeAction{{label: "重试保存", run: a.saveShortcuts}})
}

// SavePendingShortcuts 在界面循环退出后补写还没有落盘的键位。
func (a *App) SavePendingShortcuts() {
	if a.persistPrefs() && a.set.kbSaved < a.set.kbRev {
		_ = a.prefs.Save()
	}
}

// shortcutKeycap 画可点击录制的键帽行。
func (a *App) shortcutKeycap(c *ui.Context, sp shortcutSpec) {
	t := a.tk
	combo := a.shortcutLabel(sp.id)
	if runtime.GOOS != "darwin" {
		combo = strings.ReplaceAll(a.shortcutDisplay(sp.id), "+", " ")
	}
	rec := a.set.recID == sp.id
	cap := ui.ButtonBase(c).Key("kb-" + sp.id).Height(theme.Px(24)).PaddingX(6).Radius(t.RSm()).Cursor(ui.CursorPointer).Shrink(0)
	switch {
	case rec:
		cap.Background(t.WarnSoft).Border(1, t.Warn)
	case cap.Hovered():
		cap.Background(t.Fill2).Border(1, t.Bd3)
	default:
		cap.Border(1, t.Bd2)
	}
	cap.OnClick(func() { a.set.recID = sp.id; a.set.kbWarn = "" })
	cap.Children(func() {
		if rec {
			ui.Text(c, "按下新快捷键…").FontSize(theme.FsCap).TextColor(t.Warn)
		} else if combo == "" {
			ui.Text(c, "未设置").FontSize(theme.FsCap).TextColor(t.Tx3)
		} else {
			keycap(c, combo)
		}
	})
}

func shortcutGroupsLive() []setGroup {
	byGroup := map[string][]shortcutSpec{}
	order := []string{}
	for _, sp := range shortcutTable {
		if _, ok := byGroup[sp.group]; !ok {
			order = append(order, sp.group)
		}
		byGroup[sp.group] = append(byGroup[sp.group], sp)
	}
	var groups []setGroup
	for _, gname := range order {
		items := byGroup[gname]
		rows := make([]setRow, len(items))
		for i, sp := range items {
			sp := sp
			var detail string
			switch {
			case sp.scope() == shortcutInEditor:
				detail = "焦点位于编辑区时生效。"
			case sp.scope() == shortcutInTerminal:
				detail = "焦点位于终端时生效。"
			case sp.id == "toggleTerminal" || sp.id == "newTerminal":
				detail = "在工作台中生效，包括终端。"
			case sp.scope() == shortcutInEditor|shortcutElsewhere:
				detail = "在工作台中生效，不占用终端输入。"
			}
			rows[i] = rCustom(sp.title, detail, func(a *App, c *ui.Context) { a.shortcutKeycap(c, sp) })
		}
		groups = append(groups, setGroup{title: gname, rows: rows})
	}
	return groups
}

// shortcutWarnBar 冲突提示条。
func (a *App) shortcutWarnBar(c *ui.Context) {
	if a.set.kbWarn == "" {
		return
	}
	t := a.tk
	ui.Row(c).Gap(8).Padding(6, 4).Radius(t.RSm()).Background(t.WarnSoft).Border(1, t.Warn).Children(func() {
		kit.Ic(c, "alert", kit.S12).TextColor(t.Warn)
		ui.Text(c, a.set.kbWarn).FontSize(theme.FsCap).TextColor(t.Warn)
	})
}
