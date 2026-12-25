package app

import (
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// mdRestoreMarkers 只恢复解析器认出的标记，提示和实际写回共用这一步。
// 重新解析后必须与编辑结果一致，避免覆盖用户修改的链接目标或文字格式。
func mdRestoreMarkers(raw, edited, editedKey string) string {
	if raw == edited || !strings.ContainsAny(raw, "*+_~.)[<:@") {
		return edited
	}
	before, after := mdStructure(raw), mdStructure(edited)
	if before.Len() != after.Len() {
		return edited
	}
	var out strings.Builder
	at := 0
	replace := func(start, end int, original string) {
		if edited[start:end] != original {
			out.WriteString(edited[at:start])
			out.WriteString(original)
			at = end
		}
	}
	for i := 1; i < before.Len(); i++ {
		a, b := before.Block(i), after.Block(i)
		if a.Kind != b.Kind || a.Parent != b.Parent {
			return edited
		}
		switch a.Kind {
		case parser.Item:
			if a.Ordered == b.Ordered {
				// 勾选状态由编辑器决定。只有仍为已勾选时才恢复大写的 [X]。
				checked := a.Task == parser.Checked && b.Task == parser.Checked
				replace(b.Start, b.Start+len(mdItemMarker(edited, b, checked)), mdItemMarker(raw, a, checked))
			}
		case parser.Paragraph, parser.Heading:
			oldMarks, newMarks := mdInlineMarkers(before.Inlines(i)), mdInlineMarkers(after.Inlines(i))
			if len(oldMarks) != len(newMarks) {
				continue
			}
			for j, next := range newMarks {
				prev := oldMarks[j]
				replace(next.start, next.end, raw[prev.start:prev.end])
			}
		}
	}
	if at == 0 && out.Len() == 0 {
		return edited
	}
	out.WriteString(edited[at:])
	if restored := out.String(); mdBlockSemKey(restored) == editedKey {
		return restored
	}
	return edited
}

func mdItemMarker(source string, item *parser.Block, checked bool) string {
	s := source[item.Start:]
	if checked {
		return mdTaskLinePrefix.FindString(s)
	}
	return s[:strings.IndexByte(s, item.Marker)+1]
}

type mdMarkerSpan struct{ start, end int }

// mdInlineMarkers 取出行内文字前后及中间的标记，文字和行内代码留给编辑器。
// 例如 **[手册](a)** 和 [**手册**](a) 的嵌套顺序不同，但都只有一段可编辑文字。
// 自动链接也有前后两个标记，裸网址的两个标记长度均为零。
func mdInlineMarkers(inlines []parser.Inline) []mdMarkerSpan {
	var marks []mdMarkerSpan
	for i := 0; i < len(inlines); i = inlines[i].Next {
		part := inlines[i]
		switch part.Kind {
		case parser.Emphasis, parser.Strong, parser.Strikethrough, parser.Link:
			at := part.Start
			for j := i + 1; j < part.Next; {
				child := inlines[j]
				switch child.Kind {
				case parser.Emphasis, parser.Strong, parser.Strikethrough, parser.Link:
					j++
					continue
				}
				marks = append(marks, mdMarkerSpan{start: at, end: child.Start})
				at = child.End
				j = child.Next
			}
			marks = append(marks, mdMarkerSpan{start: at, end: part.End})
		}
	}
	return marks
}
