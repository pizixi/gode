package app

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"golang.org/x/net/html"
)

type mdHTMLLayout struct {
	body     string
	aligns   []mdAlignment
	anchors  map[string]int
	details  map[int]*mdHTMLTag
	pictures map[int]mdPicture
	tables   map[int]string
	spans    []mdSourceSpan
}

// HTML 转换生成的标题、图片和围栏没有可直接写回的位置。只映射原文区间，
// 折叠段中的每行还需跳过投影时补上的引用前缀。
type mdSourceSpan struct{ start, end, view int }

func (layout *mdHTMLLayout) projectBlocks(blocks map[int]int) map[int]int {
	projected := make(map[int]int, len(blocks))
	for offset, index := range blocks {
		i := sort.Search(len(layout.spans), func(i int) bool { return layout.spans[i].end > offset })
		if i < len(layout.spans) && offset >= layout.spans[i].start {
			span := layout.spans[i]
			projected[span.view+offset-span.start] = index
		}
	}
	return projected
}

type mdAlignment struct {
	at    int
	align parser.Align
}

func (layout *mdHTMLLayout) alignAt(offset int) parser.Align {
	index := sort.Search(len(layout.aligns), func(index int) bool { return layout.aligns[index].at > offset })
	if index == 0 {
		return parser.AlignNone
	}
	return layout.aligns[index-1].align
}

func (layout *mdHTMLLayout) anchor(doc *parser.Document, name string) int {
	at, explicit := layout.anchors[name]
	name = strings.ToLower(name)
	for index := 1; index < doc.Len(); index++ {
		block := doc.Block(index)
		if explicit {
			if block.Next > index+1 || block.Start < at && block.End <= at {
				continue
			}
		} else if block.Kind != parser.Heading || mdHeadingSlug(doc.Inlines(index)) != name {
			continue
		}
		for parent := block.Parent; parent > 0; parent = doc.Block(parent).Parent {
			if tag := layout.details[doc.Block(parent).Start]; tag != nil {
				tag.open = true
			}
		}
		return index
	}
	return -1
}

func mdHeadingSlug(spans []parser.Inline) string {
	var title strings.Builder
	for _, span := range spans {
		switch span.Kind {
		case parser.Text, parser.Code, parser.Math, parser.Mention, parser.Reference:
			title.WriteString(span.Text)
		case parser.SoftBreak, parser.LineBreak:
			title.WriteByte(' ')
		}
	}
	return markdown.Slug(title.String())
}

func mdBlockHTMLTags(doc *parser.Document, index int) []mdHTMLTag {
	block := doc.Block(index)
	raw := doc.Source()[block.Start:block.End]
	if len(raw) > 64<<10 || !strings.Contains(raw, "<") {
		return nil
	}
	var tokens []mdHTMLToken
	switch block.Kind {
	case parser.HTMLBlock:
		tokens = mdHTMLTokens(raw, block.Start)
		if (strings.Contains(raw, "```") || strings.Contains(raw, "~~~")) && (len(tokens) == 0 || tokens[0].Data != "pre") {
			return nil
		}
	case parser.Paragraph, parser.Heading:
		if block.Kind == parser.Paragraph && mdHasTableDelimiter(raw) {
			return nil
		}
		cursor := block.Start
		appendGap := func(end int) {
			if gap := doc.Source()[cursor:end]; gap != "" {
				tokens = append(tokens, mdHTMLToken{Token: html.Token{Type: html.TextToken, Data: gap}, start: cursor, end: end})
			}
		}
		for _, span := range doc.Inlines(index) {
			if span.Kind != parser.HTML {
				continue
			}
			if span.Start < cursor || span.End > block.End || len(tokens) >= 256 {
				return nil
			}
			appendGap(span.Start)
			tokens = append(tokens, mdHTMLTokens(doc.Source()[span.Start:span.End], span.Start)...)
			cursor = span.End
		}
		if len(tokens) == 0 {
			return nil
		}
		appendGap(block.End)
	}
	return mdHTMLTags(tokens)
}

func newMDHTMLLayout(doc *parser.Document, tables map[int]string) *mdHTMLLayout {
	source := doc.Source()
	var tags []mdHTMLTag
	for index := range doc.Children(0) {
		block := doc.Block(index)
		if raw, ok := tables[block.Start]; ok && block.Kind == parser.CodeBlock {
			tags = append(tags, mdHTMLTag{start: block.Start, end: block.End, kind: "table", text: raw})
		} else if block.Kind == parser.HTMLBlock || block.Kind == parser.Paragraph || block.Kind == parser.Heading {
			tags = append(tags, mdBlockHTMLTags(doc, index)...)
		}
		if len(tags) > 2048 {
			return nil
		}
	}
	useful := false
	var stack []int
	for index := range tags {
		tag := &tags[index]
		switch tag.kind {
		case "start":
			if len(stack) >= 16 {
				return nil
			}
			stack = append(stack, index)
		case "end":
			if len(stack) == 0 || tags[stack[len(stack)-1]].name != tag.name {
				stack = stack[:0]
				continue
			}
			opening := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			tags[opening].pair, tag.pair = index, opening
			useful = true
		case "summary":
			if len(stack) > 0 {
				parent := &tags[stack[len(stack)-1]]
				if parent.name == "details" && strings.TrimSpace(source[parent.end:tag.start]) == "" {
					parent.end = tag.end
					if tag.text != "" {
						parent.text = tag.text
					}
				}
			}
		case "image", "code":
			useful = true
		}
	}
	if !useful {
		return nil
	}
	return mdProjectHTML(source, tags)
}

type mdQuoteWriter struct {
	strings.Builder
	depth, limit int
	lineStart    bool
}

func (out *mdQuoteWriter) contentOffset() int {
	if out.lineStart {
		return out.Len() + 2*out.depth
	}
	return out.Len()
}

func (out *mdQuoteWriter) write(value string) {
	if out.depth == 0 && value != "" {
		out.WriteString(value)
		out.lineStart = value[len(value)-1] == '\n'
		return
	}
	for line := range strings.Lines(value) {
		if out.Len() > out.limit {
			return
		}
		if out.lineStart {
			for range out.depth {
				out.WriteString("> ")
			}
		}
		out.WriteString(line)
		out.lineStart = line[len(line)-1] == '\n'
	}
}

var mdLabelEscape = strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`, "*", `\*`, "_", `\_`, "`", "\\`", "<", "&lt;", ">", "&gt;", "&", "&amp;", "\r", " ", "\n", " ")
var mdDestEscape = strings.NewReplacer(`\`, `\\`, "<", "%3C", ">", "%3E", "\r", "%0D", "\n", "%0A", "&", "&amp;")

func mdProjectHTML(source string, tags []mdHTMLTag) *mdHTMLLayout {
	layout := &mdHTMLLayout{details: make(map[int]*mdHTMLTag), pictures: make(map[int]mdPicture), tables: make(map[int]string), anchors: make(map[string]int)}
	out := mdQuoteWriter{lineStart: true, limit: len(source) + 2<<20}
	out.Grow(len(source))
	var alignStack []parser.Align
	heading := false
	cursor := 0
	writeSource := func(text string) {
		if heading {
			out.write(strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "\n", " "))
			return
		}
		start := cursor
		write := func(part string) {
			layout.spans = append(layout.spans, mdSourceSpan{start: start, end: start + len(part), view: out.contentOffset()})
			out.write(part)
			start += len(part)
		}
		if out.depth == 0 {
			write(text)
			return
		}
		for line := range strings.Lines(text) {
			write(line)
		}
	}
	for index := range tags {
		tag := &tags[index]
		if tag.kind == "summary" || (tag.kind == "start" || tag.kind == "end") && tag.pair < 0 {
			continue
		}
		gap := source[cursor:tag.start]
		if line := strings.LastIndexByte(gap, '\n'); line >= 0 && strings.TrimSpace(gap[line+1:]) == "" {
			gap = gap[:line+1]
		}
		writeSource(gap)
		cursor = tag.end
		if tag.id != "" {
			if _, exists := layout.anchors[tag.id]; !exists {
				layout.anchors[tag.id] = out.contentOffset()
			}
		}
		switch {
		case tag.kind == "code":
			out.write("\n\n" + tag.text + "\n\n")
		case tag.kind == "table":
			layout.tables[out.contentOffset()] = tag.text
			out.write("```\n```")
		case tag.kind == "image":
			layout.pictures[out.contentOffset()] = tag.picture
			out.write("![" + mdLabelEscape.Replace(tag.picture.alt) + "](<" + mdDestEscape.Replace(tag.picture.src) + ">)")
		case tag.name == "a":
			if tag.kind == "start" && tag.text != "" {
				out.write("[")
			} else if tag.kind == "end" && tags[tag.pair].text != "" {
				out.write("](<" + mdDestEscape.Replace(tags[tag.pair].text) + ">)")
			}
		default:
			out.write("\n\n")
			if tag.kind == "start" {
				align := tag.align
				if align == parser.AlignNone && len(alignStack) > 0 {
					align = alignStack[len(alignStack)-1]
				}
				alignStack = append(alignStack, align)
				layout.aligns = append(layout.aligns, mdAlignment{at: out.Len(), align: align})
				switch {
				case tag.name == "details":
					layout.details[out.contentOffset()] = tag
					out.write(">\n")
					out.depth++
				case len(tag.name) == 2 && tag.name[0] == 'h':
					heading = true
					out.write(strings.Repeat("#", int(tag.name[1]-'0')) + " ")
				}
			} else {
				if len(tag.name) == 2 && tag.name[0] == 'h' {
					heading = false
				}
				alignStack = alignStack[:len(alignStack)-1]
				align := parser.AlignNone
				if len(alignStack) > 0 {
					align = alignStack[len(alignStack)-1]
				}
				layout.aligns = append(layout.aligns, mdAlignment{at: out.Len(), align: align})
				if tag.name == "details" {
					out.depth--
					out.write("\n\n")
				}
			}
		}
		if out.Len() > out.limit {
			return nil
		}
	}
	writeSource(source[cursor:])
	if out.Len() > out.limit {
		return nil
	}
	layout.body = out.String()
	return layout
}
