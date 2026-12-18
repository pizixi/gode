package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/theme"
)

// 每个围栏持有独立的编辑器，跨帧保留词法状态、选区、滚动位置和撤销记录。
// version 只记录已同步到外层 Markdown 的代码版本。
type mdCodeEdit struct {
	view    editor.State
	version uint64
}

func (a *App) mdCommitCodeEdit(tab *ideTab, md *mdState, segment *mdSeg) {
	state := segment.codeEdit
	buffer := state.view.Buffer
	version := buffer.Version()
	if version == state.version || !md.canEdit(tab) {
		return
	}
	start := len(md.front) + segment.offset
	end := start + len(segment.raw)
	if start < 0 || end > tab.buf.Len() || tab.buf.Slice(start, end) != segment.raw {
		a.toast = "代码块已被修改，请重新进入编辑"
		md.loaded = false
		a.frameSoon()
		return
	}
	replacement, ok := mdReplaceCodeBody(segment.raw, buffer.String())
	if !ok {
		a.toast = "无法识别代码围栏，请切到源码编辑"
		return
	}
	state.version = version
	if replacement == segment.raw {
		return
	}
	tab.buf.Edit(editor.Edit{Start: start, End: end, Text: replacement})
	delta := len(replacement) - len(segment.raw)
	for _, other := range md.segs {
		if other.offset > segment.offset {
			other.offset += delta
		}
	}
	segment.raw = replacement
	segment.native = replacement + segment.post
	segment.dirty = true
	md.ver, md.edited = tab.buf.Version(), true
	uxLog.Debug("写入 Markdown 代码块", "path", tab.path, "bytes", buffer.Len())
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

func (a *App) mdCodeHeight(lines int) float32 {
	height := float32(lines) * a.mdPreviewFontSize() * mdCodeLineHeight
	return clamp(height+theme.Px(16), theme.Px(88), theme.Px(420))
}

func (a *App) documentCodeEditor(c *ui.Context, tab *ideTab, md *mdState, segment *mdSeg, language string, code func() string) bool {
	if segment == nil || !md.canEdit(tab) {
		return false
	}
	label := codeCardLabel(language)
	if segment.codeEdit == nil {
		if _, ok := mdReplaceCodeBody(segment.raw, ""); !ok {
			return false
		}
		buffer := editor.NewBuffer(code())
		buffer.SetLanguage(mdCodeLang(language))
		segment.codeEdit = &mdCodeEdit{
			version: buffer.Version(),
			view: editor.State{
				Buffer: buffer, Label: "编辑代码块：" + label,
				TabSize: 4, LineHeight: mdCodeLineHeight, LineNumbers: editor.LineNumbersOff,
				NoFolding: true, NoIndentGuides: true, NoActiveLine: true, NoScrollPastEnd: true,
			},
		}
	}
	view := &segment.codeEdit.view
	view.Theme = segment.options.Theme.CodeColors
	view.Font = codeUIFont(a.mdPreviewFontSize())
	a.documentCodeCard(c, label, view.Buffer.String, func() {
		height := a.mdCodeHeight(view.Buffer.LineCount())
		ui.Column(c).FillWidth().MinWidth(0).Height(height).Padding(theme.Px(8), theme.Px(12)).Background(a.tk.BG).Clip().Children(func() {
			editor.View(c.Key("md-code-edit"), view).Fill()
		})
		a.mdCommitCodeEdit(tab, md, segment)
	})
	return true
}
