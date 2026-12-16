package app

import (
	"time"
	"weak"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
)

// 界面以字素计列，缓冲区以字节计列。落在 Tab 内部的目标向前对齐。
func editorColumn(line string, tabWidth, maxByte, maxCol int) (offset, column int) {
	if tabWidth < 1 {
		tabWidth = 4
	}
	iter := graphemes.FromString(line)
	for column < maxCol && offset < maxByte && iter.Next() {
		next := column + 1
		if iter.Value() == "\t" {
			next = column + tabWidth - column%tabWidth
		}
		if next > maxCol || iter.End() > maxByte {
			break
		}
		offset, column = iter.End(), next
	}
	return offset, column
}

func (a *App) columnWidth(tab *ideTab) int {
	if width := a.editorIndent(tab).Width; width > 0 {
		return width
	}
	return languageIndentWidth(tab)
}

func (a *App) columnOffset(tab *ideTab, line, col int) int {
	if col <= 0 {
		return 0
	}
	text := tab.buf.Line(line)
	off, _ := editorColumn(text, a.columnWidth(tab), len(text), col)
	return off
}

type cursorLabel struct {
	buffer    weak.Pointer[editor.Buffer]
	busy      bool
	version   uint64
	selection editor.Selection
	width     int
	label     string
}

func (a *App) positionText(tab *ideTab, compact bool) string {
	s := tab.st.Selection()
	width := a.columnWidth(tab)
	if compact {
		s.Anchor = s.Head
	}
	cache := &tab.positionLabel
	version := tab.buf.Version()
	if cache.label != "" && cache.buffer.Value() == tab.buf && cache.version == version && cache.selection == s && cache.width == width {
		return cache.label
	}
	snap := tab.buf.Snapshot()
	pos := snap.Pos(s.Head)
	if pos.Col > 64<<10 || s.End()-s.Start() > 64<<10 {
		if !cache.busy {
			cache.busy = true
			buf := tab.buf
			a.bg("统计选区与列号", func() func() {
				defer diag.SpanSlow("ide", "统计选区与列号", 50*time.Millisecond)()
				label := formatPosition(snap, s, width, pos)
				return func() {
					*cache = cursorLabel{buffer: weak.Make(buf), version: version, selection: s, width: width, label: label}
				}
			})
		}
		if cache.busy {
			return "行 " + itoa(pos.Line+1) + "，列 …"
		}
		return cache.label
	}
	label := formatPosition(snap, s, width, pos)
	*cache = cursorLabel{buffer: weak.Make(tab.buf), busy: cache.busy, version: version, selection: s, width: width, label: label}
	return label
}

func formatPosition(snap editor.Snapshot, s editor.Selection, width int, pos editor.Pos) string {
	col := 0
	if pos.Col > 0 {
		_, col = editorColumn(snap.Slice(s.Head-pos.Col, s.Head), width, pos.Col, pos.Col*width)
	}
	label := "行 " + itoa(pos.Line+1) + "，列 " + itoa(col+1)
	if s.Start() != s.End() {
		count := 0
		iter := graphemes.FromString(snap.Slice(s.Start(), s.End()))
		for iter.Next() {
			count++
		}
		lines := snap.LineOf(s.End()-1) - snap.LineOf(s.Start()) + 1
		label += " · 已选 " + itoa(count) + " 个字符 · " + itoa(lines) + " 行"
	}
	return label
}
