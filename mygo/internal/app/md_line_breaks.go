package app

import (
	"regexp"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/egoist/mygo/ui/richtext"
)

const mdHardBreakSpaces = "  "

type mdLineBreak struct{ start, end int }
type mdLineBreaks []mdLineBreak

func mdSoftBreaks(doc *parser.Document) mdLineBreaks {
	var breaks mdLineBreaks
	source := doc.Source()
	for index := 1; index < doc.Len(); index++ {
		block := doc.Block(index)
		if (block.Kind != parser.Paragraph && block.Kind != parser.Heading) || doc.LineCount(index) < 2 {
			continue
		}
		if mdHasTableDelimiter(source[block.Start:block.End]) {
			continue
		}
		inlines := doc.Inlines(index)
		if mdPictureGroup(inlines) {
			continue
		}
		for position, part := range inlines {
			if part.Kind != parser.SoftBreak || position > 0 && mdPictureBreak(inlines[position-1]) {
				continue
			}
			if part.Start < part.End && part.End <= len(source) && (source[part.Start] == '\n' || source[part.Start] == '\r') {
				breaks = append(breaks, mdLineBreak{start: part.Start, end: part.End})
			}
		}
	}
	return breaks
}

func (breaks mdLineBreaks) before(offset int) int {
	return sort.Search(len(breaks), func(index int) bool { return breaks[index].start >= offset })
}

func (breaks mdLineBreaks) project(source string, offset int, editable bool) string {
	var view strings.Builder
	cursor := 0
	for _, line := range breaks[breaks.before(offset):] {
		if line.end > offset+len(source) {
			break
		}
		start := line.start - offset
		view.WriteString(source[cursor:start])
		if editable {
			view.WriteRune('\u2028')
			cursor = line.end - offset
		} else {
			view.WriteString(mdHardBreakSpaces)
			cursor = start
		}
	}
	if view.Len() == 0 {
		return source
	}
	view.WriteString(source[cursor:])
	return view.String()
}

var mdContinuation = regexp.MustCompile(`^((?:[ \t]*>[ \t]?)*[ \t]*)([-+*] |[0-9]+[.)] )?`)

func mdEditedSource(text richtext.Text) string {
	serialized := text.Markdown()
	if !strings.ContainsRune(serialized, '\u2028') {
		return serialized
	}
	var body strings.Builder
	for line := range strings.Lines(serialized) {
		if strings.ContainsRune(line, '\u2028') {
			prefix := mdContinuation.FindStringSubmatch(line)
			indent := prefix[1] + strings.Repeat(" ", len(prefix[2]))
			line = strings.ReplaceAll(line, "\u2028", "\n"+indent)
		}
		body.WriteString(line)
	}
	return body.String()
}

func (breaks mdLineBreaks) viewOffset(offset int) int {
	return offset + len(mdHardBreakSpaces)*breaks.before(offset)
}

func mdShiftOffsets[Value any](items map[int]Value, breaks mdLineBreaks) map[int]Value {
	if len(items) == 0 {
		return items
	}
	shifted := make(map[int]Value, len(items))
	for offset, value := range items {
		shifted[breaks.viewOffset(offset)] = value
	}
	return shifted
}

func (preview *mdReadPreview) preserveLines(doc *parser.Document) {
	if doc.Source() != preview.body {
		doc = mdStructure(preview.body)
	}
	breaks := mdSoftBreaks(doc)
	if len(breaks) == 0 {
		return
	}
	preview.body = breaks.project(preview.body, 0, false)
	preview.tables = mdShiftOffsets(preview.tables, breaks)
	preview.blocks = mdShiftOffsets(preview.blocks, breaks)
	if layout := preview.layout; layout != nil {
		layout.body = preview.body
		layout.details = mdShiftOffsets(layout.details, breaks)
		layout.pictures = mdShiftOffsets(layout.pictures, breaks)
		layout.tables = preview.tables
		for name, offset := range layout.anchors {
			layout.anchors[name] = breaks.viewOffset(offset)
		}
		for index, align := range layout.aligns {
			layout.aligns[index].at = breaks.viewOffset(align.at)
		}
	}
}
