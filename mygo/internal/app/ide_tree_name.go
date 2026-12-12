package app

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"gode/internal/theme"
)

func treeCapitalName(name string, directory bool) bool {
	if !directory {
		if dot := strings.LastIndexByte(name, '.'); dot > 0 {
			name = name[:dot]
		}
	}
	capitals := 0
	for _, letter := range name {
		if unicode.IsUpper(letter) {
			capitals++
		} else if unicode.IsLetter(letter) {
			return false
		}
	}
	return capitals >= 2
}

func treeNameMatch(name, foldedQuery string) (int, int) {
	if foldedQuery != "" {
	positions:
		for start := range name {
			end := start
			for _, want := range foldedQuery {
				if end == len(name) {
					return 0, 0
				}
				letter, width := utf8.DecodeRuneInString(name[end:])
				if unicode.ToLower(letter) != want {
					continue positions
				}
				end += width
			}
			return start, end
		}
	}
	return 0, 0
}

func treeNameFont(label ui.Element, capitals bool) ui.Element {
	size, spacing := theme.Px(13.5), float32(0)
	if capitals {
		size, spacing = theme.FsBody, -.1*theme.UIScale()
	}
	return label.Font("system-ui").FontSize(size).FontWeight(400).LetterSpacing(spacing).FontFeatures("pnum")
}

func treeNameSpans(name string, start, end int, accent ui.Color) []ui.Span {
	var spans []ui.Span
	var run ui.Span
	from := 0
	for offset, letter := range name {
		var size float32
		if letter >= 0x3000 && (letter <= 0x303f || letter >= 0xff01 && letter <= 0xff60 || unicode.In(letter, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)) {
			size = theme.Px(12.5)
		} else if letter >= utf8.RuneSelf && unicode.IsMark(letter) {
			size = run.Size
		}
		match := offset >= start && offset < end
		if match == run.Underline && size == run.Size {
			continue
		}
		if offset > from {
			run.Text = name[from:offset]
			spans = append(spans, run)
		}
		from = offset
		run = ui.Span{Size: size, Underline: match}
		if match {
			run.Color = accent
		}
	}
	if from == 0 && run.Size == 0 && !run.Underline {
		return nil
	}
	run.Text = name[from:]
	return append(spans, run)
}

func (a *App) treeNameLabel(c *ui.Context, name string, directory bool, foldedQuery string) ui.Element {
	var label ui.Element
	start, end := treeNameMatch(name, foldedQuery)
	if spans := treeNameSpans(name, start, end, a.tk.AcTx); len(spans) > 0 {
		label = ui.RichText(c, spans...)
	} else {
		label = ui.Text(c, name)
	}
	label = treeNameFont(label, treeCapitalName(name, directory)).Grow(1).MinWidth(0).SingleLine()
	if label.Truncated() {
		a.wrappedTooltip(c, label, func() string { return name })
	}
	return label
}
