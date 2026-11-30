package app

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/kit"
	"gode/internal/theme"
)

// shortcutSpec 是一条可录制的快捷键。
type shortcutSpec struct {
	id, title, group, def string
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
	{id: "rightPanel", title: "切换右侧面板", group: "工作台", def: "⌘ ⌥ B"},
	{id: "scm", title: "源代码管理", group: "工作台", def: "⌃ ⇧ G"},
	{id: "find", title: "当前文件查找", group: "编辑器", def: "⌘ F"},
	{id: "search", title: "项目内搜索", group: "工作台", def: "⇧ ⌘ F"},
	{id: "symbols", title: "转到符号", group: "编辑器", def: "⇧ ⌘ O"},
	{id: "save", title: "保存", group: "编辑器", def: "⌘ S"},
	{id: "comment", title: "行注释", group: "编辑器", def: "⌘ /"},
	{id: "format", title: "格式化文档", group: "编辑器", def: "⇧ ⌥ F"},
	{id: "codeAction", title: "源代码操作", group: "编辑器", def: "⌘ ."},
	{id: "goDef", title: "转到定义", group: "编辑器", def: "F12"},
	{id: "findRefs", title: "查找所有引用", group: "编辑器", def: "⇧ F12"},
	{id: "splitRight", title: "向右拆分", group: "编辑器", def: "⌘ \\"},
	{id: "wrap", title: "切换自动换行", group: "编辑器", def: "⌥ Z"},
	{id: "reopenTab", title: "重新打开已关闭标签", group: "编辑器", def: "⇧ ⌘ T"},
	{id: "gotoLine", title: "转到行", group: "编辑器", def: "⌃ G"},
	{id: "blockComment", title: "块注释", group: "编辑器", def: "⌥ ⇧ A"},
	{id: "selectNext", title: "添加下一个匹配", group: "编辑器", def: "⌘ D"},
	{id: "selectAllMatches", title: "选中所有匹配", group: "编辑器", def: "⇧ ⌘ L"},
	{id: "termFind", title: "终端查找", group: "终端", def: "⌘ F"},
	{id: "termClear", title: "终端清屏", group: "终端", def: "⌘ K"},
}

func prefKeyShortcut(id string) string { return "shortcuts." + id }

func (a *App) shortcutLabel(id string) string {
	if s := a.prefs.Str(prefKeyShortcut(id), ""); s != "" {
		return s
	}
	if id == "termClear" && runtime.GOOS != "darwin" {
		return ""
	}
	for _, sp := range shortcutTable {
		if sp.id == id {
			return sp.def
		}
	}
	return ""
}

func keyName(s string) ui.Key {
	if len(s) == 1 {
		ch := strings.ToUpper(s)[0]
		if ch >= 'A' && ch <= 'Z' {
			return ui.KeyA + ui.Key(ch-'A')
		}
	}
	switch strings.ToLower(s) {
	case "k":
		return ui.KeyK
	case "n":
		return ui.KeyN
	case "e":
		return ui.KeyE
	case "j":
		return ui.KeyJ
	case "f":
		return ui.KeyF
	case "s":
		return ui.KeyS
	case "o":
		return ui.KeyO
	case "b":
		return ui.KeyB
	case "1":
		return ui.Key1
	case "2":
		return ui.Key2
	case "3":
		return ui.Key3
	case "4":
		return ui.Key4
	case "tab":
		return ui.KeyTab
	case "esc", "escape":
		return ui.KeyEscape
	case "enter", "⏎", "return":
		return ui.KeyEnter
	case ",":
		return ui.KeyComma
	case "/":
		return ui.KeySlash
	case "`":
		return ui.KeyBackquote
	case "↑":
		return ui.KeyUp
	default:
		return 0
	}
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

func keyLabel(k ui.Key) string {
	if k >= ui.KeyA && k <= ui.KeyZ {
		return string(rune('A' + (k - ui.KeyA)))
	}
	switch k {
	case ui.KeyK:
		return "K"
	case ui.KeyN:
		return "N"
	case ui.KeyE:
		return "E"
	case ui.KeyJ:
		return "J"
	case ui.KeyF:
		return "F"
	case ui.KeyS:
		return "S"
	case ui.KeyO:
		return "O"
	case ui.KeyB:
		return "B"
	case ui.Key1:
		return "1"
	case ui.Key2:
		return "2"
	case ui.Key3:
		return "3"
	case ui.Key4:
		return "4"
	case ui.KeyTab:
		return "Tab"
	case ui.KeyEscape:
		return "esc"
	case ui.KeyEnter:
		return "⏎"
	case ui.KeyComma:
		return ","
	case ui.KeySlash:
		return "/"
	case ui.KeyBackquote:
		return "`"
	case ui.KeyUp:
		return "↑"
	default:
		return fmt.Sprintf("%d", k)
	}
}

type shortcutScope uint8

const (
	shortcutInEditor shortcutScope = 1 << iota
	shortcutInTerminal
	shortcutElsewhere
)

func (s shortcutSpec) scope() shortcutScope {
	if s.group == "终端" {
		return shortcutInTerminal
	}
	if s.group == "编辑器" && s.id != "save" && s.id != "wrap" {
		return shortcutInEditor
	}
	return shortcutInEditor | shortcutInTerminal | shortcutElsewhere
}

func (a *App) shortcutConflict(id, combo string) string {
	mods, key := parseShortcut(combo)
	if key == 0 {
		return ""
	}
	var scope shortcutScope
	for _, spec := range shortcutTable {
		if spec.id == id {
			scope = spec.scope()
			break
		}
	}
	for _, sp := range shortcutTable {
		if sp.id == id || scope&sp.scope() == 0 {
			continue
		}
		otherMods, otherKey := parseShortcut(a.shortcutLabel(sp.id))
		if mods == otherMods && key == otherKey {
			return "「" + sp.title + "」（" + sp.group + "）"
		}
	}
	return ""
}

// recordShortcut 结束录制并写入偏好。
func (a *App) recordShortcut(mods ui.Modifiers, key ui.Key) {
	id := a.set.recID
	if id == "" || key == 0 {
		return
	}
	combo := formatCombo(mods, key)
	if other := a.shortcutConflict(id, combo); other != "" {
		a.set.kbWarn = "与" + other + "的快捷键冲突"
		a.set.recID = ""
		return
	}
	a.prefs.Set(prefKeyShortcut(id), combo)
	a.refreshShortcutBindings()
	a.set.kbWarn = ""
	a.set.recID = ""
	setLog.Info("快捷键已录制", "id", id, "combo", combo)
}

// shortcutEvent 判断当前按键是否匹配录制的组合。
func shortcutEvent(c *ui.Context, label string) bool {
	mods, key := parseShortcut(label)
	return key != 0 && c.Shortcut(mods, key)
}

func parseShortcut(label string) (mods ui.Modifiers, key ui.Key) {
	parts := strings.Fields(label)
	for _, p := range parts {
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
			key = keyName(p)
		}
	}
	return mods, key
}

func (a *App) shortcutDisplay(id string) string {
	mods, key := parseShortcut(a.shortcutLabel(id))
	if key == 0 {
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

type keyBinding struct {
	mods ui.Modifiers
	key  ui.Key
}

func (k keyBinding) matches(e ui.InputEvent) bool {
	return k.key != 0 && e.Key == k.key && e.Mods == k.mods
}

func (a *App) refreshShortcutBindings() {
	mods, key := parseShortcut(a.shortcutLabel("rightPanel"))
	a.rightPanelBinding = keyBinding{mods: mods, key: key}
	mods, key = parseShortcut(a.shortcutLabel("termFind"))
	a.termFindBinding = keyBinding{mods: mods, key: key}
	mods, key = parseShortcut(a.shortcutLabel("termClear"))
	a.termClearBinding = keyBinding{mods: mods, key: key}

	a.editorBindings = nil
	specs := []struct {
		id      string
		command editor.Command
	}{{"find", editor.Find}, {"comment", editor.ToggleComment}, {"selectNext", editor.SelectNext}, {"selectAllMatches", editor.SelectAllMatches}}
	for _, spec := range specs {
		mods, key := parseShortcut(a.prefs.Str(prefKeyShortcut(spec.id), ""))
		if key == 0 {
			continue
		}
		for _, original := range editor.DefaultBindings() {
			if original.Command == spec.command && (original.Mods != mods || original.Key != key) {
				original.Command = editor.NoCommand
				a.editorBindings = append(a.editorBindings, original)
			}
		}
		a.editorBindings = append(a.editorBindings, editor.Binding{Mods: mods, Key: key, Command: spec.command})
	}
}

func (a *App) shortcutHit(c *ui.Context, id string, defMods ui.Modifiers, defKey ui.Key) bool {
	if label := a.shortcutLabel(id); label != "" {
		return shortcutEvent(c, label)
	}
	return c.Shortcut(defMods, defKey)
}

var recordBinds = []struct {
	mods ui.Modifiers
	key  ui.Key
}{
	{ui.Cmd, ui.KeyK}, {ui.Cmd, ui.KeyN}, {ui.Cmd, ui.KeyE}, {ui.Cmd, ui.KeyJ},
	{ui.Cmd, ui.KeyF}, {ui.Cmd, ui.KeyS}, {ui.Cmd, ui.KeyO}, {ui.Cmd, ui.KeyB},
	{ui.Cmd, ui.KeyP}, {ui.Cmd | ui.Shift, ui.KeyP},
	{ui.Cmd, ui.KeyComma}, {ui.Cmd, ui.KeySlash}, {ui.Cmd, ui.KeyTab},
	{ui.Cmd, ui.Key1}, {ui.Cmd, ui.Key2}, {ui.Cmd, ui.Key3}, {ui.Cmd, ui.Key4},
	{ui.Cmd | ui.Shift, ui.KeyN}, {ui.Cmd | ui.Shift, ui.KeyF}, {ui.Cmd | ui.Shift, ui.KeyO},
	{ui.Cmd | ui.Shift, ui.KeyTab}, {ui.Cmd | ui.Shift, ui.KeyM},
	{ui.Cmd | ui.Alt, ui.KeyB}, {ui.Ctrl | ui.Shift, ui.KeyG},
	{ui.Cmd, ui.KeyEnter}, {0, ui.KeyEscape}, {0, ui.KeyUp},
}

// shortcutRecordCapture 录制层:挂在设置页根上捕获下一步按键。
func (a *App) shortcutRecordCapture(c *ui.Context) {
	if a.set.recID == "" {
		return
	}
	ui.Row(c).Gap(8).Padding(8, 12).Margin(0, 0, 8, 0).Background(a.tk.WarnSoft).Radius(a.tk.RSm()).Children(func() {
		ui.Text(c, "正在录制快捷键:按下一组键,或 Esc / 点别处取消").FontSize(theme.FsCap).TextColor(a.tk.Warn).Grow(1)
		kit.Btn(c, "取消", kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(func() { a.set.recID = ""; a.set.kbWarn = "" })
	})
	for _, b := range recordBinds {
		b := b
		c.OnShortcut(b.mods, b.key, func() { a.recordShortcut(b.mods, b.key) })
	}
	c.OnShortcut(0, ui.KeyEscape, func() { a.set.recID = ""; a.set.kbWarn = "" })
}

func (a *App) resetShortcuts() {
	for _, sp := range shortcutTable {
		a.prefs.Reset(prefKeyShortcut(sp.id))
	}
	a.refreshShortcutBindings()
	a.set.kbWarn = ""
	setLog.Info("已恢复默认快捷键")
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
			switch sp.scope() {
			case shortcutInEditor:
				detail = "焦点位于编辑区时生效。"
			case shortcutInTerminal:
				detail = "焦点位于终端时生效。"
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
