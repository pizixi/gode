package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

// mdCodeEdit 保存一个代码围栏的原位编辑状态，提交时只替换围栏正文。
type mdCodeEdit struct {
	key, source, original, draft string
	active, focus                bool
	commit, cancel               func()
}

func (a *App) mdBeginCodeEdit(tab *ideTab, md *mdState, segment *mdSeg, language, code string) {
	if tab == nil || tab.buf == nil || tab.st == nil || tab.st.ReadOnly || md == nil || md.readOnly || md.unsafe != "" || md.ver != tab.buf.Version() {
		return
	}
	state := segment.codeEdit
	if state == nil {
		state = &mdCodeEdit{key: "md-code-edit-" + tab.id + "-" + itoa(segment.offset)}
		segment.codeEdit = state
	}
	state.source, state.original, state.draft = segment.raw, code, code
	state.active, state.focus = true, false
	state.commit = func() { a.mdCommitCodeEdit(tab, md, segment, state) }
	state.cancel = func() { a.mdCancelCodeEdit(state) }
	uxLog.Info("开始编辑 Markdown 代码块", "path", tab.path, "language", language)
	a.frameSoon()
}

func (a *App) mdCommitCodeEdit(tab *ideTab, md *mdState, segment *mdSeg, state *mdCodeEdit) {
	if state == nil || !state.active {
		return
	}
	if tab == nil || tab.buf == nil || md == nil || md.ver != tab.buf.Version() {
		a.mdCancelCodeEdit(state)
		return
	}
	start := len(md.front) + segment.offset
	source := tab.buf.String()
	if start < 0 || start+len(state.source) > len(source) || source[start:start+len(state.source)] != state.source {
		a.toast = "代码块已被修改，请重新进入编辑"
		a.mdCancelCodeEdit(state)
		return
	}
	replacement, ok := mdReplaceCodeBody(state.source, state.draft)
	if !ok {
		a.toast = "无法识别代码围栏，请切到源码编辑"
		return
	}
	updated := source[:start] + replacement + source[start+len(state.source):]
	if updated != source {
		tab.buf.Set(updated)
		md.edited = true
		md.loaded = false
		md.reader, md.viewReader, md.viewOptions, md.viewBase = nil, nil, nil, nil
		uxLog.Info("保存 Markdown 代码块", "path", tab.path, "bytes", len(state.draft))
	}
	segment.codeEdit = nil
	a.mdCancelCodeEdit(state)
}

func (a *App) mdCancelCodeEdit(state *mdCodeEdit) {
	if state == nil {
		return
	}
	state.draft = state.original
	state.active, state.focus = true, false
	a.frameSoon()
}

// mdReplaceCodeBody 保留原围栏和语言信息，只替换代码正文。
func mdReplaceCodeBody(raw, draft string) (string, bool) {
	openEnd := strings.IndexByte(raw, '\n')
	if openEnd < 0 {
		return "", false
	}
	openEnd++
	opening := strings.TrimSpace(raw[:openEnd-1])
	if len(opening) < 3 || opening[0] != 96 && opening[0] != '~' {
		return "", false
	}
	fence := opening[0]
	length := 0
	for length < len(opening) && opening[length] == fence {
		length++
	}
	if length < 3 {
		return "", false
	}
	lineStart := openEnd
	for lineStart < len(raw) {
		lineEnd := strings.IndexByte(raw[lineStart:], '\n')
		if lineEnd < 0 {
			lineEnd = len(raw)
		} else {
			lineEnd += lineStart
		}
		line := strings.TrimSpace(raw[lineStart:lineEnd])
		if len(line) >= length && strings.Trim(line, string(fence)) == "" {
			if draft != "" && !strings.HasSuffix(draft, "\n") {
				draft += "\n"
			}
			return raw[:openEnd] + draft + raw[lineStart:], true
		}
		if lineEnd == len(raw) {
			break
		}
		lineStart = lineEnd + 1
	}
	return "", false
}

func (a *App) documentCodeEditor(c *ui.Context, language string, state *mdCodeEdit) {
	if state == nil {
		return
	}
	t := a.tk
	card := ui.Column(c).MinWidth(0).FillWidth().Direction(ui.LeftToRight).Background(t.Sunken).
		Border(1, t.Ac).Radius(t.RMd()).Clip().Role(ui.RoleGroup).Label("编辑代码块：" + language)
	card.Children(func() {
		ui.Row(c).Height(theme.Px(28)).Shrink(0).PaddingX(theme.Px(10)).Gap(6).AlignItems(ui.Center).
			Background(t.Fill1).BorderWidth(0, 0, 1, 0).BorderColor(t.Bd1).Children(func() {
			kit.Ic(c, "code", kit.S12).TextColor(t.AcTx)
			ui.Text(c, language).Grow(1).MinWidth(0).SingleLine().FontWeight(500).FontSize(theme.FsCap).TextColor(t.Tx2).Unselectable()
			kit.Btn(c, "保存", kit.BtnOpt{Small: true, Variant: kit.BtnPri, Tip: "保存代码块 ⌘↩"}).OnClick(state.commit)
			kit.Btn(c, "取消", kit.BtnOpt{Small: true, Variant: kit.BtnGhost, Tip: "取消编辑 Esc"}).OnClick(state.cancel)
		})
		lines := strings.Count(state.draft, "\n") + 1
		height := clamp(float32(lines)*a.FlowMonoSize()*1.55+theme.Px(16), theme.Px(88), theme.Px(420))
		in := ui.TextArea(c.Key(state.key), &state.draft).Height(height).NoWrap().Padding(theme.Px(8), theme.Px(12)).
			Background(t.BG).BorderWidth(0).Font(theme.CodeFont()).FontSize(a.FlowMonoSize()).LineHeight(1.55).TabSize(4).
			TextColor(t.Tx1).FocusRing(false)
		in.OnTextKey(func(key ui.TextKey) bool {
			switch {
			case key.Key == ui.KeyEnter && key.Mods == ui.Cmd:
				state.commit()
				return true
			case key.Key == ui.KeyEscape && key.Mods == 0:
				state.cancel()
				return true
			}
			return false
		})
		if state.focus {
			state.focus = false
			in.Focus()
		}
	})
}
