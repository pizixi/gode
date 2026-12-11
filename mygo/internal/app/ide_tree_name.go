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
	size, spacing := theme.FsBody, .1*theme.UIScale()
	if capitals {
		size, spacing = theme.Px(12.5), -spacing
	}
	return label.Font("system-ui").FontSize(size).FontWeight(400).LetterSpacing(spacing).FontFeatures("pnum")
}

func (a *App) treeNameLabel(c *ui.Context, name string, directory bool, foldedQuery string) ui.Element {
	var label ui.Element
	if start, end := treeNameMatch(name, foldedQuery); end > start {
		label = ui.RichText(c, ui.Span{Text: name[:start]}, ui.Span{Text: name[start:end], Color: a.tk.AcTx, Underline: true}, ui.Span{Text: name[end:]})
	} else {
		label = ui.Text(c, name)
	}
	label = treeNameFont(label, treeCapitalName(name, directory)).Grow(1).MinWidth(0).SingleLine()
	if label.Truncated() {
		a.wrappedTooltip(c, label, func() string { return name })
	}
	return label
}
