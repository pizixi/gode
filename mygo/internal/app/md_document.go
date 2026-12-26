package app

import (
	"net/url"
	"path"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"gode/internal/kit"
	"gode/internal/theme"
	"gode/internal/workspace"
)

var mdHeadingScale = [...]float32{1.75, 1.45, 1.2, 1.1, 1, 1}

const mdExtensions = parser.Default | parser.ExtDollarMath

// mdDocumentOptionsAt 创建 Markdown 文档视图的渲染选项。sourceOffset 是当前原生区块
// 在整份文档正文中的字节偏移，用于把任务复选框的行号准确回写到共享缓冲区。
func (a *App) mdDocumentOptionsAt(tab *ideTab, md *mdState, sourceOffset int) *markdown.Options {
	base := a.mdOptions()
	reader := md.reader
	sameImages := md.images != nil && md.images.project == a.ide.fs && md.viewPath == tab.path
	if sameImages && md.viewBase == base && md.viewOffset == sourceOffset && md.viewOptions != nil {
		return md.viewOptions
	}
	look := *base.Theme
	look.Font = "system-ui"
	look.BlockSpacing, look.ItemSpacing = .8, .24
	look.CodeColors, look.CodeBlockPadding = a.editorSyntaxTheme(a.editorTheme()), .85
	look.Rule, look.Checkbox = a.tk.Bd1, a.tk.AcTx
	look.TableStripe = a.tk.Tx1.Alpha(.025)
	for level, size := range mdHeadingScale {
		look.Headings[level] = markdown.HeadingStyle{Size: size, Weight: 600, Color: a.tk.Tx1, Top: .85, Bottom: .4}
	}
	look.Headings[5].Color = a.tk.Tx2
	options := &markdown.Options{
		Theme: &look, Extensions: mdExtensions, HTML: a.mdHTMLFallback,
		Math: func(c *ui.Context, tex string) {
			ui.Column(c).FillWidth().MinWidth(0).Background(a.tk.Fill1).Radius(a.tk.RSm()).Label("块级公式（TeX）").Children(func() {
				kit.HScroll(c).MinWidth(0).Children(func() {
					ui.Text(c, tex).Font(theme.CodeFont()).FontSize(a.mdPreviewFontSize()).LineHeight(1.5).NoWrap().Padding(theme.Px(8), theme.Px(12))
				})
			})
		},
		InlineMath: a.mdInlineMath,
		OnLink:     func(dest string) { a.openDocumentLink(tab, dest) },
		LinkMenu: func(menu *ui.Menu, dest string) {
			if target, memory := a.documentLinkPath(tab, dest); memory {
				if menuItem(menu, "在工作区打开").Chosen() {
					a.openDocumentLink(tab, dest)
				}
				if menuItem(menu, "复制链接").Chosen() {
					a.copyOut(dest, "链接")
				}
			} else {
				a.linkMenu(menu, target)
			}
		},
	}
	a.setDocumentCodeRenderer(options, tab, md, nil)
	if !sameImages {
		md.images.release()
		_, document := mdDocumentRoot(a.ide.fs, tab.path)
		md.images = &mdImageContext{key: new(byte), project: a.ide.fs, document: document, load: mdDocumentImages(a.ide.fs, tab.path)}
	}
	// markdown.View 负责渲染带正文的图片。使用同一份文档相对加载器，避免
	// 内嵌图片按项目根目录解析，也不会因为预览而访问远程地址。
	options.LoadImage = md.images.load
	if reader == nil && md.canEdit(tab) {
		options.OnTask = func(line int, checked bool) {
			a.mdToggleTask(tab, md, sourceOffset, line, checked)
		}
	}
	var layout *mdHTMLLayout
	var tables map[int]string
	if reader != nil {
		layout, tables = reader.layout, reader.tables
		if tables != nil {
			options.Extensions &^= parser.ExtTables
		}
	}
	var aligned *markdown.Options
	if layout != nil {
		options.AnchorBlock = layout.anchor
		aligned = &markdown.Options{
			Theme:          &look,
			Extensions:     options.Extensions,
			OnLink:         options.OnLink,
			LinkMenu:       options.LinkMenu,
			LoadImage:      options.LoadImage,
			CodeBlock:      options.CodeBlock,
			Math:           options.Math,
			InlineMath:     options.InlineMath,
			HTML:           options.HTML,
			ShareSelection: true,
		}
	}
	codeBlock := options.Block
	options.Block = func(c *ui.Context, doc *parser.Document, index int) bool {
		block := doc.Block(index)
		root := block.Parent == 0 || layout != nil && layout.details[doc.Block(block.Parent).Start] != nil
		if reader != nil && root && md.canEdit(tab) {
			if i, ok := reader.blocks[block.Start]; ok {
				s := md.segs[i]
				if s.code && block.Kind == parser.CodeBlock || s.table && block.Kind == parser.Table {
					a.mdSegment(c, tab, md, i)
					return true
				}
				if s.markup || s.doc != nil && layout != nil && mdTextAlign(layout.alignAt(block.Start)) != ui.Start {
					if a.mdFragmentEditor(c, tab, md, i) {
						return true
					}
				} else if s.doc != nil {
					a.mdSegment(c, tab, md, i)
					return true
				}
			}
		}
		if tables != nil {
			if raw, ok := tables[block.Start]; ok && block.Kind == parser.CodeBlock {
				a.previewTableText(c.Key(index), raw, true)
				return true
			}
			if block.Kind == parser.Paragraph {
				if raw := doc.Source()[block.Start:block.End]; mdHasTableDelimiter(raw) {
					a.previewTableText(c.Key(index), raw, true)
					return true
				}
			}
		}
		if layout != nil && block.Kind == parser.Quote {
			if tag := layout.details[block.Start]; tag != nil {
				a.mdDetailsHeader(c, tag)
				return !tag.open
			}
		}
		if a.mdPictureRow(c, md, doc, index, layout, options) {
			return true
		}
		if layout != nil && root && mdAlignedBlock(c, doc, index, mdTextAlign(layout.alignAt(block.Start)), aligned) {
			return true
		}
		return codeBlock(c, doc, index)
	}
	md.viewBase, md.viewPath, md.viewOffset, md.viewOptions = base, tab.path, sourceOffset, options
	return options
}

// 跨段引用和嵌套表格必须保留原始标记。只在编辑当前块时显示原文，
// 失焦后重新解析引用，未改动的段落始终按原始字节拼接。
func (a *App) mdFragmentEditor(c *ui.Context, tab *ideTab, md *mdState, index int) bool {
	s := md.segs[index]
	if md.fragment != s {
		slot := ui.Box(c).Absolute().Top(0).Right(0).Size(theme.Px(20), theme.Px(20))
		if slot.InViewMargin(theme.Px(160)) || slot.FocusWithin() {
			slot.Children(func() {
				kit.Ib(c, "edit", kit.IbOpt{Small: true, Tip: "编辑此段"}).OnClick(func() {
					md.fragment, md.fragmentFocused = s, false
					uxLog.Info("编辑 Markdown 区块", "path", tab.path, "index", index)
				})
			})
		}
		return false
	}
	finish := func() {
		md.fragment = nil
		if s.dirty {
			md.loaded = false
		}
		a.frameSoon()
	}
	in := ui.TextArea(c.Key("md-fragment-"+tab.id+"-"+itoa(index)), &s.raw).FillWidth().Lines(1, 12).
		FontSize(a.mdPreviewFontSize()).LineHeight(mdTextLineHeight).Padding(6, 8).Label("编辑 Markdown 区块")
	in.OnTextKey(func(event ui.TextKey) bool {
		if event.Key != ui.KeyEscape || event.Mods != 0 {
			return false
		}
		finish()
		return true
	})
	if in.Changed() {
		s.dirty = true
		a.mdWriteSegs(tab, md, nil)
	}
	if !md.fragmentFocused {
		in.Focus()
		md.fragmentFocused = true
	} else if !in.Focused() {
		finish()
	}
	return true
}

// mdInlineMath 让行内公式保持在正文基线上，并保留 TeX 源码用于复制。
// 这里使用等宽斜体呈现公式，避免引入平台相关的数学字体或联网服务。
func (a *App) mdInlineMath(tex string, size float32) (markdown.InlineObject, bool) {
	tex = strings.TrimSpace(tex)
	if tex == "" || len(tex) > 4096 {
		return markdown.InlineObject{}, false
	}
	fontSize := max(size*.88, theme.Px(10))
	layout := ui.ShapeText(tex, ui.Font{Family: theme.CodeFont(), Size: fontSize, Italic: true}, 0)
	width, height := layout.Size()
	if width <= 0 || height <= 0 || width > 4096 {
		return markdown.InlineObject{}, false
	}
	padX := max(theme.Px(3), size*.18)
	depth := max(size*.18, height*.18)
	return markdown.InlineObject{
		Width:  width + padX*2,
		Height: height,
		Depth:  depth,
		Draw: func(p *ui.Painter, rect ui.Rect) {
			p.Fill(rect, a.tk.Ac.Alpha(.09), a.tk.RXs())
			p.TextLayout(layout, rect.X+padX, rect.Y+(rect.H-height)/2, a.tk.AcTx)
		},
	}, true
}

func (a *App) documentLinkPath(tab *ideTab, dest string) (string, bool) {
	root, document := mdDocumentRoot(a.ide.fs, tab.path)
	rel, ok := mdImagePath(document, dest)
	if !ok || root == nil {
		return dest, false
	}
	if _, memory := root.(*workspace.Mem); !memory {
		return root.Abs(rel), false
	}
	if multi, ok := workspace.Unwrap(a.ide.fs).(*workspace.Multi); ok {
		if index, _, found := multi.Split(tab.path); found {
			rel = path.Join(multi.Roots()[index].Name, rel)
		}
	}
	return rel, true
}

func (a *App) openDocumentLink(tab *ideTab, dest string) {
	if strings.HasPrefix(dest, "#") && tab.md != nil {
		if anchor, err := url.PathUnescape(dest[1:]); err == nil && anchor != "" {
			tab.md.anchor, tab.md.anchorVersion = anchor, tab.md.anchorVersion+1
			a.frameSoon()
		}
		return
	}
	if target, memory := a.documentLinkPath(tab, dest); memory {
		a.ide.openFile(target, true)
	} else {
		a.openMdLink(target)
	}
}

func (a *App) mdNativeSection(c *ui.Context, tab *ideTab, md *mdState, segment *mdSeg) {
	base := md.viewOptions
	if md.reader == nil {
		base = a.mdDocumentOptionsAt(tab, md, len(md.front)+segment.offset)
	}
	edit := func() {
		if tab.md != md || tab.st == nil || md.ver != tab.buf.Version() {
			return
		}
		offset := len(md.front) + segment.offset
		if offset > tab.buf.Len() {
			return
		}
		a.setMdMode(tab, true)
		tab.st.Select(offset, offset)
		a.focusEditor = tab
	}
	box := ui.Column(c).FillWidth().MinWidth(0).Margin(theme.Px(4), 0)
	// 长文档中推迟创建屏外代码编辑器，按实际字号和行数为代码卡预留空间。
	if segment.code && segment.markup && segment.codeEdit == nil && !box.InViewMargin(theme.Px(240)) {
		box.Height(theme.Px(28) + a.mdCodeHeight(strings.Count(segment.raw, "\n")))
		return
	}
	if !segment.code {
		kit.CtxMenu(box, func(menu *ui.Menu) {
			if menuItem(menu, "在源码中编辑此块").Chosen() {
				edit()
			}
		})
	}
	if segment.code && segment.base != base {
		segment.base = base
		segment.options = &markdown.Options{Theme: base.Theme, Extensions: base.Extensions}
		a.setDocumentCodeRenderer(segment.options, tab, md, segment)
	}
	if segment.options != nil {
		base = segment.options
	}
	box.Children(func() { markdown.View(c, segment.native, base) })
}

func codeCardLabel(language string) string {
	if codeBlockPlain(language) {
		return "纯文本"
	}
	if known := mdCodeLang(language); known != nil {
		return known.Name
	}
	return clipRunes(language, 32)
}

// 编辑、阅读和分页共用同一张代码卡。点击时再取整块正文，包含刚刚输入的内容。
func (a *App) documentCodeCard(c *ui.Context, language string, code func() string, picker, body func()) {
	tokens := a.tk
	card := ui.Column(c).MinWidth(0).FillWidth().Direction(ui.LeftToRight).Background(tokens.Sunken).
		Clip().Role(ui.RoleGroup).Label("代码块：" + language)
	card.Children(func() {
		var copyCode bool
		ui.Row(c).Height(theme.Px(28)).Shrink(0).PaddingX(theme.Px(10)).Gap(6).AlignItems(ui.Center).
			Background(tokens.Fill1).BorderWidth(0, 0, 1, 0).BorderColor(tokens.Bd1).Children(func() {
			kit.Ic(c, "code", kit.S12).TextColor(tokens.Tx3)
			if picker != nil {
				picker()
			} else {
				ui.Text(c, language).Grow(1).MinWidth(0).SingleLine().FontWeight(500).FontSize(theme.FsCap).TextColor(tokens.Tx2).Unselectable()
			}
			copyCode = kit.Btn(c, "复制", kit.BtnOpt{Small: true, Variant: kit.BtnGhost, Tip: "复制完整代码"}).Clicked()
		})
		body()
		if copyCode {
			a.copyOut(code(), "代码")
		}
	})
}

func (a *App) setDocumentCodeRenderer(options *markdown.Options, tab *ideTab, md *mdState, segment *mdSeg) {
	options.CodeBlock = func(c *ui.Context, block *markdown.CodeBlockView) {
		if isMermaidInfo(block.Info) {
			var picker func()
			if segment != nil && md.canEdit(tab) {
				if _, ok := mdParseFence(segment.raw); ok {
					picker = func() { a.mdLanguageButton(c, tab, md, segment, "Mermaid") }
				}
			}
			a.foldMermaidBlock(c, block, picker)
			return
		}
		if a.documentCodeEditor(c, tab, md, segment, block.Code) {
			return
		}
		a.documentCodeCard(c, codeCardLabel(block.Language), block.Code, nil, func() {
			kit.VScroll(c).MinWidth(0).MaxHeight(theme.Px(360)).Children(func() { block.Body(c) })
		})
	}
	options.Block = func(c *ui.Context, doc *parser.Document, index int) bool {
		block := doc.Block(index)
		if block.Kind != parser.CodeBlock || block.End-block.Start <= 32<<10 && doc.LineCount(index) <= 160 {
			return false
		}
		if a.documentCodeEditor(c, tab, md, segment, func() string { return doc.Lines(index) }) {
			return true
		}
		box := ui.Column(c).MinWidth(0).FillWidth()
		type codePage struct {
			source, text string
			part         int
		}
		page := ui.Local(box, "code-page", func() codePage { return codePage{} })
		if raw := doc.Source()[block.Start:block.End]; raw != page.source {
			*page = codePage{source: raw, text: doc.Lines(index)}
		}
		box.Children(func() {
			shown, count := previewPart(page.text, page.part)
			a.documentCodeCard(c, codeCardLabel(block.Language()), func() string { return page.text }, nil, func() {
				ui.Row(c).Gap(6).Padding(4, 10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "大代码块 · "+itoa(page.part+1)+" / "+itoa(count)).FontSize(theme.FsCap).TextColor(a.tk.Tx3)
					kit.Btn(c, "上一段", kit.BtnOpt{Small: true, Disabled: page.part == 0}).OnClick(func() { page.part = max(0, page.part-1) })
					kit.Btn(c, "下一段", kit.BtnOpt{Small: true, Disabled: page.part+1 >= count}).OnClick(func() { page.part = min(count-1, page.part+1) })
				})
				kit.XYScroll(c).Key("md-code-page-" + itoa(page.part)).MinWidth(0).MaxHeight(theme.Px(360)).Children(func() {
					ui.Column(c).Shrink(0).Padding(theme.Px(8), theme.Px(12)).Selectable().Children(func() {
						size := a.mdPreviewFontSize()
						lines := a.mdCodeLines(mdCodeLang(block.Language()), shown, size, false)
						if lines == nil {
							ui.Text(c, shown).NoWrap().Font(theme.CodeFont()).FontSize(size).TabSize(4).LineHeight(mdCodeLineHeight)
							return
						}
						for _, line := range lines {
							ui.RichText(c, line...).NoWrap().FontSize(size).TabSize(4).LineHeight(mdCodeLineHeight)
						}
					})
				})
			})
		})
		return true
	}
}
