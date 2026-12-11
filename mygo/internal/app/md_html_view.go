package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"gode/internal/kit"
	"gode/internal/theme"
)

func (a *App) mdDetailsHeader(c *ui.Context, tag *mdHTMLTag) {
	header := ui.ButtonBase(c.Key(tag.start)).FillWidth().MinWidth(0).Padding(6, 10).Gap(6).
		Justify(ui.Start).AlignItems(ui.Center).Border(1, a.tk.Bd1).Radius(a.tk.RSm()).Label(tag.text).Expanded(tag.open)
	if header.Hovered() {
		header.Background(a.tk.Fill1)
	}
	header.OnClick(func() {
		tag.open = !tag.open
		uxLog.Info("切换 Markdown 折叠段", "展开", tag.open)
	})
	header.Children(func() {
		icon := "chevR"
		if tag.open {
			icon = "chevD"
		}
		kit.Ic(c, icon, kit.S12).TextColor(a.tk.Tx3)
		ui.Text(c, tag.text).MinWidth(0).FontSize(theme.FsBody).FontWeight(600).TextColor(a.tk.Tx1)
	})
}

func mdTextAlign(align parser.Align) ui.Align {
	switch align {
	case parser.AlignCenter:
		return ui.Center
	case parser.AlignRight:
		return ui.End
	}
	return ui.Start
}

func mdReferenceLabel(raw string) string {
	raw = strings.TrimPrefix(raw, "!")
	if len(raw) < 2 || raw[0] != '[' || raw[len(raw)-1] != ']' {
		return ""
	}
	if strings.HasSuffix(raw, "][]") {
		return raw[:len(raw)-2]
	}
	for index := len(raw) - 2; index > 0; index-- {
		if raw[index] == '[' && raw[index-1] == ']' {
			slashes := 0
			for prev := index - 2; prev >= 0 && raw[prev] == '\\'; prev-- {
				slashes++
			}
			if slashes%2 == 0 {
				return raw[index:]
			}
		}
	}
	return raw
}

func mdAlignedSource(doc *parser.Document, index int) string {
	block := doc.Block(index)
	var text strings.Builder
	if block.Kind == parser.Heading {
		text.WriteString(strings.Repeat("#", block.Level) + " ")
	}
	text.WriteString(doc.Lines(index))
	seen := make(map[string]bool)
	for _, span := range doc.Inlines(index) {
		if (span.Kind == parser.Link || span.Kind == parser.Image) && !span.Auto {
			if label := mdReferenceLabel(doc.Source()[span.Start:span.End]); label != "" && !seen[label] {
				if text.Len()+len(label)+len(span.Dest)+len(span.Title) > 64<<10 {
					return ""
				}
				seen[label] = true
				text.WriteString("\n" + label + ": <" + mdDestEscape.Replace(span.Dest) + ">")
				if span.Title != "" {
					text.WriteString(" \"" + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(span.Title) + "\"")
				}
				text.WriteByte('\n')
			}
		}
	}
	return text.String()
}

func mdAlignedBlock(c *ui.Context, doc *parser.Document, index int, align ui.Align, options *markdown.Options) bool {
	block := doc.Block(index)
	if align == ui.Start || block.Kind != parser.Paragraph && block.Kind != parser.Heading || block.End-block.Start > 32<<10 {
		return false
	}
	for _, span := range doc.Inlines(index) {
		if span.Kind == parser.FootnoteRef {
			return false
		}
	}
	box := ui.Column(c).FillWidth().MinWidth(0).TextAlign(align)
	type aligned struct {
		doc      *parser.Document
		revision uint32
		source   string
	}
	content := ui.Local(box, "aligned", func() aligned { return aligned{} })
	if content.doc != doc || content.revision != block.Revision() {
		*content = aligned{doc: doc, revision: block.Revision(), source: mdAlignedSource(doc, index)}
	}
	if content.source == "" {
		return false
	}
	box.Children(func() { markdown.View(c, content.source, options).FillWidth().MinWidth(0) })
	return true
}
