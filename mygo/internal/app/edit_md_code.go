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
	view     editor.State
	version  uint64
	language string
}

// 只替换目标块的指定字节范围，保留共享源码编辑器的选区、行尾及撤销边界。
func (a *App) mdEditBlock(tab *ideTab, md *mdState, segment *mdSeg, edit editor.Edit) bool {
	if !md.canEdit(tab) || edit.Start < 0 || edit.End < edit.Start || edit.End > len(segment.raw) {
		return false
	}
	start := len(md.front) + segment.offset
	end := start + len(segment.raw)
	if start < 0 || end > tab.buf.Len() || tab.buf.Slice(start, end) != segment.raw {
		a.toast = "文档内容已变化，请重新编辑此块"
		md.loaded = false
		a.frameSoon()
		return false
	}
	if segment.raw[edit.Start:edit.End] == edit.Text {
		return false
	}
	tab.buf.Edit(editor.Edit{Start: start + edit.Start, End: start + edit.End, Text: edit.Text})
	delta := len(edit.Text) - (edit.End - edit.Start)
	for _, other := range md.segs {
		if other.offset > segment.offset {
			other.offset += delta
		}
	}
	segment.raw = segment.raw[:edit.Start] + edit.Text + segment.raw[edit.End:]
	if segment.code {
		segment.native = segment.raw + segment.post
	}
	segment.dirty = true
	md.ver, md.edited = tab.buf.Version(), true
	return true
}

func (a *App) mdCommitCodeEdit(tab *ideTab, md *mdState, segment *mdSeg) {
	state := segment.codeEdit
	buffer := state.view.Buffer
	version := buffer.Version()
	if version == state.version || !md.canEdit(tab) {
		return
	}
	fence, ok := mdParseFence(segment.raw)
	if !ok {
		a.toast = "无法识别代码围栏，请切到源码编辑"
		return
	}
	state.version = version
	if a.mdEditBlock(tab, md, segment, fence.bodyEdit(segment.raw, buffer.String())) {
		uxLog.Debug("写入 Markdown 代码块", "path", tab.path, "bytes", buffer.Len())
	}
}

// raw 已由 Markdown 解析器按顶层块切好，不把缩进代码或未闭合围栏当作可编辑块。
type mdFence struct {
	open, width, body, closing int
	langStart, langEnd         int
}

func mdParseFence(raw string) (mdFence, bool) {
	var f mdFence
	line, _, ok := strings.Cut(raw, "\n")
	if !ok || mdIndent(line) > 3 || !mdFenceOpen(line) {
		return f, false
	}
	f.open = mdIndent(line)
	mark := raw[f.open]
	if mark != 96 && mark != '~' {
		return f, false
	}
	for f.open+f.width < len(line) && line[f.open+f.width] == mark {
		f.width++
	}
	f.body = len(line) + 1
	f.closing = strings.LastIndexByte(raw, '\n') + 1
	end := raw[f.closing:]
	closeMark := strings.TrimSpace(end)
	if mdIndent(end) > 3 || len(closeMark) < f.width || strings.Trim(closeMark, string(mark)) != "" {
		return f, false
	}
	info := strings.TrimLeft(line[f.open+f.width:], " \t")
	f.langStart = len(line) - len(info)
	// 支持 {.go #id}、go{1,3} 和直接跟在围栏后的属性，保留其余标记。
	if strings.HasPrefix(info, "{.") {
		f.langStart += 2
	} else if strings.HasPrefix(info, "{") && strings.HasSuffix(info, "}") && mdCodeLang(info) != nil {
		f.langStart++
	} else if strings.HasPrefix(info, ".") {
		f.langStart++
	}
	token := line[f.langStart:]
	if i := strings.IndexAny(token, " \t\r{}"); i >= 0 {
		token = token[:i]
	}
	if strings.Contains(token, "=") || strings.HasPrefix(token, "#") {
		token = ""
	}
	f.langEnd = f.langStart + len(token)
	return f, true
}

// 粘贴嵌套代码示例时同步加长两端围栏，避免正文里的反引号提前结束当前块。
func (f mdFence) bodyEdit(raw, draft string) editor.Edit {
	if draft != "" && !strings.HasSuffix(draft, "\n") {
		draft += "\n"
	}
	// 解析器按开围栏缩进去掉行首空格，写回时补回这一层。
	if draft != "" && f.open > 0 {
		indent := raw[:f.open]
		draft = indent + strings.ReplaceAll(strings.TrimSuffix(draft, "\n"), "\n", "\n"+indent) + "\n"
	}
	mark := string(raw[f.open])
	width := f.width
	for line := range strings.Lines(draft) {
		s := strings.TrimSpace(line)
		if len(s) >= width && mdIndent(line) <= 3 && strings.Trim(s, mark) == "" {
			width = len(s) + 1
		}
	}
	if width == f.width {
		return editor.Edit{Start: f.body, End: f.closing, Text: draft}
	}
	closeLine := raw[f.closing:]
	at := f.closing + mdIndent(closeLine)
	newMark := strings.Repeat(mark, width)
	suffix := strings.TrimLeft(raw[at:], mark)
	tail := strings.Repeat(mark, max(width, len(raw[at:])-len(suffix)))
	return editor.Edit{Start: f.open, End: len(raw) - len(suffix), Text: newMark + raw[f.open+f.width:f.body] + draft + raw[f.closing:at] + tail}
}

func (a *App) mdCodeHeight(lines int) float32 {
	height := float32(lines) * a.mdPreviewFontSize() * mdCodeLineHeight
	return clamp(height+theme.Px(16), theme.Px(88), theme.Px(420))
}

func (a *App) documentCodeEditor(c *ui.Context, tab *ideTab, md *mdState, segment *mdSeg, code func() string) bool {
	if segment == nil || !md.canEdit(tab) {
		return false
	}
	if segment.codeEdit == nil {
		f, ok := mdParseFence(segment.raw)
		if !ok {
			return false
		}
		language := segment.raw[f.langStart:f.langEnd]
		buffer := editor.NewBuffer(code())
		buffer.SetLanguage(mdCodeLang(language))
		segment.codeEdit = &mdCodeEdit{
			language: language,
			version:  buffer.Version(),
			view: editor.State{
				Buffer:  buffer,
				TabSize: 4, LineHeight: mdCodeLineHeight, LineNumbers: editor.LineNumbersOff,
				NoFolding: true, NoIndentGuides: true, NoActiveLine: true, NoScrollPastEnd: true,
			},
		}
	}
	view := &segment.codeEdit.view
	label := codeCardLabel(segment.codeEdit.language)
	view.Label = "编辑代码块：" + label
	view.Theme = segment.options.Theme.CodeColors
	view.Font = codeUIFont(a.mdPreviewFontSize())
	a.documentCodeCard(c, label, view.Buffer.String, func() {
		a.mdLanguageButton(c, tab, md, segment, label)
	}, func() {
		height := a.mdCodeHeight(view.Buffer.LineCount())
		ui.Column(c).FillWidth().MinWidth(0).Height(height).Padding(theme.Px(8), theme.Px(12)).Background(a.tk.BG).Clip().Children(func() {
			editor.View(c.Key("md-code-edit"), view).Fill()
		})
		a.mdCommitCodeEdit(tab, md, segment)
	})
	return true
}
