package app

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
)

const (
	mdDefaultView      = 0
	mdEditorLimit      = 256 // 同时构建的混排编辑器上限
	mdWysiwyg     int8 = 1   // 标签上手动选了所见即所得
	mdSource      int8 = 2   // 标签上手动选了源码
)

// isMarkdownFile 按扩展名判断是不是 Markdown 文件。
func isMarkdownFile(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".markdown", ".mdc":
		return true
	}
	return false
}

// mdState 是一个 Markdown 标签的所见即所得状态。
type mdState struct {
	doc                   *richtext.Document
	ver                   uint64      // 文档是按缓冲区的这一版建的
	front                 string      // 文件开头的 YAML 头(原样保留,不进文档)
	notes                 int         // 编辑后仍可能改变写法的正文块数
	edited                bool        // 在所见即所得里改过
	body                  mdBodySplit // 读入时切分的正文块(写回时只替换变了的块)
	hasTable              bool
	largeTable            bool
	reader                *mdReadPreview
	fragment              *mdSeg // 正在原位编辑标记的区块
	fragmentFocused       bool
	images                *mdImageContext
	pictureReady          time.Time
	viewBase, viewOptions *markdown.Options
	viewPath              string
	viewOffset            int
	demoReady             time.Time
	anchor                string
	anchorVersion         uint64
	failed                bool
	observed              uint64
	due                   time.Time

	loaded      bool     // 已按 ver 这一版读入过
	segs        []*mdSeg // 混排时按正文、代码、表格和其他原生区块分段，此时 doc 为 nil
	pend        []mdPend // 表格上排队等执行的结构修改
	language    *mdLanguagePicker
	undoBlock   *mdSeg // 只允许就地撤销最近一次结构修改
	undoVersion uint64
	cell        *mdCellEdit
	tablePaste  *mdTablePaste
	tableDemo   string
}

func (a *App) splitMarkdown(tab *ideTab) {
	if !isFileTab(tab) || tab.buf == nil || tab.diff || !isMarkdownFile(tab.path) {
		return
	}
	d := a.ide
	pane := int8(0)
	if d.tabOn(tab.id, d.tabs2) == tab {
		pane = 1
	}
	if other := d.tabOn(tab.id, d.paneTabs(1-pane)); d.splitDir != 0 && other != nil && other.buf != tab.buf {
		a.toast = "另一分栏的文件尚未就绪"
		return
	}
	if d.splitDir == 0 {
		a.splitEditor(1)
	}
	a.openSharedInPane(1-pane, tab)
	preview := d.curOn(1 - pane)
	if preview == nil || preview.buf != tab.buf {
		return
	}
	tab.preview, preview.preview = false, false
	a.setMdMode(tab, true)
	a.setMdMode(preview, false)
	preview.reveal = nil
	d.paneSel, *d.paneActive(pane), d.sel = pane, tab.id, tab.path
	a.focusEditor = tab
	uxLog.Info("并排编辑 Markdown", "path", tab.path)
}

// mdSource 此刻该标签是否显示源码:标签上的选择优先,否则看偏好 editor.mdView。
func (a *App) mdSource(tb *ideTab) bool {
	switch tb.mdMode {
	case mdWysiwyg:
		return false
	case mdSource:
		return true
	}
	return a.mdDefaultSource()
}

func (a *App) mdDefaultSource() bool {
	return a.prefs.Int(pMdView, mdDefaultView) != 0
}

// setMdMode 手动切换视图(切到源码时顺便把光标交还编辑器)。
func (a *App) setMdMode(tb *ideTab, src bool) {
	if tb.md != nil && tb.md.doc != nil {
		tb.md.doc.BreakUndoCoalescing()
	}
	if src {
		if tb.md != nil {
			tb.md.language = nil
			tb.md.cell = nil
			tb.md.tablePaste = nil
		}
		tb.mdMode = mdSource
	} else {
		tb.mdMode = mdWysiwyg
	}
	uxLog.Info("切换 Markdown 视图", "path", tb.path, "源码", src)
}

// toggleMdView 是命令面板 / 菜单里的「切换所见即所得 / 源码」。
func (a *App) toggleMdView() {
	if tb := a.ide.cur(); tb != nil && tb.buf != nil && isMarkdownFile(tb.path) {
		a.setMdMode(tb, !a.mdSource(tb))
	}
}

// 只允许当前预览写回对应版本的缓冲区，避免覆盖另一分栏刚写入的内容。
func (md *mdState) canEdit(tab *ideTab) bool {
	return tab != nil && tab.buf != nil && tab.st != nil && !tab.diskRO && !tab.st.ReadOnly &&
		md != nil && tab.md == md && md.loaded && !md.failed && md.ver == tab.buf.Version()
}

// mdSplitFront 把开头的 YAML 头(--- … ---,.mdc 规则文件常见)与正文分开。
func mdSplitFront(src string) (front, body string) {
	if !strings.HasPrefix(src, "---\n") {
		return "", src
	}
	rest := src[4:]
	i := strings.Index(rest, "\n---")
	if i < 0 {
		return "", src
	}
	end := 4 + i + 4
	if end < len(src) && src[end] != '\n' {
		return "", src
	}
	if end < len(src) {
		end++
	}
	return src[:end], src[end:]
}

var (
	mdTableSep  = regexp.MustCompile(`^[\s|:\-]+$`)
	mdReference = regexp.MustCompile(`(?m)^ {0,3}\[[^\]\n]+\]:`)
)

// 引用定义、脚注和 HTML 容器需要整篇解析，普通章节链接由富文本编辑器直接处理。
func mdNeedsLayout(s *mdSeg) bool {
	return s.html || s.markup || !s.code && !s.table && (mdReference.MatchString(s.raw) || mdHasTableDelimiter(s.raw))
}

func mdTableDelimiter(line string) bool {
	line = strings.TrimSpace(line)
	for strings.HasPrefix(line, ">") {
		line = strings.TrimSpace(line[1:])
	}
	return strings.Contains(line, "|") && strings.Contains(line, "-") && mdTableSep.MatchString(line)
}

func mdHasTableDelimiter(raw string) bool {
	if strings.Contains(raw, "|") {
		for line := range strings.Lines(raw) {
			if mdTableDelimiter(line) {
				return true
			}
		}
	}
	return false
}

// mdEnsure 保证文档与缓冲区同步:缓冲区版本变了(源码里改过、格式化、磁盘重载)就重新读入。
func (a *App) mdEnsure(tb *ideTab) *mdState {
	md := tb.md
	if md == nil {
		md = &mdState{}
		tb.md = md
	}
	buffer := tb.buf
	version := buffer.Version()
	if md.loaded && md.ver == version {
		return md
	}
	shared := a.mdSharedBuffer(tb)
	if a.win != nil && (shared || buffer.Len() > 64<<10) {
		if !shared {
			md.loaded = false
		}
		if !a.mdParsing {
			a.mdParsing = true
			snapshot, filename, project := buffer.Snapshot(), tb.path, a.ide.fs
			a.bg("排版 Markdown", func() func() {
				prepared := prepareMdState(filename, snapshot.String(), version)
				return func() {
					a.mdParsing = false
					if a.ide.fs == project && tb.md == md && tb.buf == buffer && buffer.Version() == version {
						md.install(prepared)
					}
				}
			})
		}
	} else {
		md.install(prepareMdState(tb.path, buffer.String(), version))
	}
	return md
}

func (a *App) mdSharedBuffer(tab *ideTab) bool {
	if a.win == nil || a.ide.splitDir == 0 {
		return false
	}
	active := a.ide.cur()
	return active != nil && active != tab && active.buf == tab.buf
}

func (tab *ideTab) clearMarkdown() {
	if tab.md != nil {
		tab.md.images.release()
		tab.md = nil
	}
}

func (md *mdState) install(prepared *mdState) {
	md.images.release()
	prepared.demoReady = md.demoReady
	prepared.pictureReady = md.pictureReady
	*md = *prepared
}

func prepareMdState(filename, src string, version uint64) (result *mdState) {
	defer diag.SpanSlow("edit", "Markdown 解析", 30*time.Millisecond, "path", filename)()
	defer func() {
		if failure := recover(); failure != nil {
			diag.Report("Markdown 排版", failure)
			result = &mdState{ver: version, loaded: true, failed: true}
		}
	}()
	md := &mdState{ver: version, loaded: true}
	front, body := mdSplitFront(src)
	structure := mdStructure(body)
	segs := mdSplitParsed(structure)
	md.front = front
	whole := slices.ContainsFunc(segs, mdNeedsLayout)
	md.hasTable = mdSegsHaveTable(segs) || whole && mdHasTableDelimiter(body)
	md.largeTable = md.hasTable && mdGridOverBudget(segs)
	if whole || len(segs) > mdEditorLimit {
		segs = mdSplitSections(structure, true)
		md.reader = prepareMdReadPreview(structure, md.largeTable, segs)
	}
	breaks := mdSoftBreaks(structure)
	if md.reader != nil || md.hasTable || slices.ContainsFunc(segs, func(seg *mdSeg) bool { return seg.native != "" }) {
		for index, sg := range segs {
			if md.reader != nil && !sg.html && !sg.table && (mdNeedsLayout(sg) || index >= mdEditorLimit) {
				// 很长的混排文档按需创建后续编辑器，避免一次构建数千个输入控件。
				sg.markup = true
				continue
			}
			if sg.native != "" {
				sg.native = breaks.project(sg.native, sg.offset, false)
				continue
			}
			if sg.table {
				continue
			}
			atTableEdge := index == 0 && len(segs) > 1 && segs[1].table || index == len(segs)-1 && index > 0 && segs[index-1].table
			if sg.raw == "" && (md.reader != nil || !atTableEdge) {
				continue
			}
			sg.prepareText(breaks)
			md.notes += sg.split.normalizedBlocks(sg.doc.Text())
		}
		md.segs = segs
	} else {
		md.body = mdSplitBodyBlocks(body)
		md.doc = richtext.NewDocument(richtext.ParseMarkdown(breaks.project(body, 0, true)))
		md.notes = md.body.normalizedBlocks(md.doc.Text())
		md.doc.SetSelection(0, 0) // 光标在开头:编辑器会滚到光标处,默认落在末尾会一上来就滚到文末
	}
	return md
}

func (s *mdSeg) prepareText(breaks mdLineBreaks) {
	s.split = mdSplitBodyBlocks(s.raw)
	s.doc = richtext.NewDocument(richtext.ParseMarkdown(breaks.project(s.raw, s.offset, true)))
	s.doc.SetSelection(0, 0)
	s.h = float32(s.doc.Text().ParagraphCount())*30 + 30
}

// mdWrite 把文档序列化回缓冲区(所见即所得里的每次修改);只替换被编辑过的块。
func (a *App) mdWrite(tb *ideTab, md *mdState) {
	if !md.canEdit(tb) {
		return
	}
	serialized := mdEditedSource(md.doc.Text())
	_, origBody := mdSplitFront(tb.buf.String())
	merged := mdPreserveBody(origBody, md.body, serialized)
	out := md.front
	if merged != "" {
		out += merged
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
	}
	orig := tb.buf.String()
	if out == orig {
		return
	}
	tb.buf.Set(out)
	md.ver = tb.buf.Version()
	md.edited = true
	_, body := mdSplitFront(out)
	md.body = mdSplitBodyBlocks(body)
	uxLog.Debug("Markdown 写回", "path", tb.path, "blocks", len(md.body.parts))
}

// rtTheme 与整篇排版共用标题比例、代码字号和列表缩进。
func (a *App) rtTheme() *richtext.Theme {
	if a.ux.rt != nil {
		return a.ux.rt
	}
	t := a.tk
	th := richtext.DefaultTheme(t.UITheme())
	th.Text, th.Muted, th.Link = t.Tx1, t.Tx3, t.AcTx
	th.Caret, th.Selection = t.Ac, t.Ac.Alpha(.22)
	th.Code, th.CodeBackground = a.inlineCodeColors()
	th.CodeSize, th.CodeFont = 1, theme.CodeFont()
	th.CodeBlockBackground = t.Sunken
	th.CodeBlockPadding = [2]float32{.8, .55}
	th.Marker, th.Checkbox = t.Tx3, t.Ok
	th.QuoteBar, th.QuoteText = t.Bd3, t.Tx2
	th.QuoteBarWidth = 3
	th.Indent = mdListIndentEm
	for level, size := range mdHeadingScale {
		th.Headings[level] = richtext.HeadingStyle{Size: size, Weight: 600, Color: t.Tx1, Top: .85, Bottom: .4}
	}
	th.Headings[5].Color = t.Tx2
	th.ParagraphSpacing = .6
	th.CodeBlockRadius = float32(t.RMd()) / a.mdPreviewFontSize()
	a.ux.rt = th
	return th
}

// 富文本编辑器用段落字体绘制有序列表的序号。
func (a *App) rtFont() ui.Font {
	return ui.Font{Size: a.mdPreviewFontSize(), LineHeight: mdTextLineHeight}
}

// rtSpans 微调预览里个别段落的着色:代码块恢复正文色(行内代码取强调色,不能殃及代码块),
// 已完成任务不加删除线、不变灰(设计稿里只靠实心勾框区分)。
func (a *App) rtSpans(p int, st richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
	t := a.tk
	switch {
	case st.CodeBlock:
		for i := range spans {
			spans[i].Color = t.Tx1
		}
	case st.Checked:
		for i := range spans {
			spans[i].Strikethrough = false
			spans[i].Color = t.Tx2
		}
	}
	return spans
}

// mdView 是 Markdown 标签的所见即所得内容(顶部已有面包屑条)。
func (a *App) mdView(c *ui.Context, tb *ideTab) {
	defer a.tableCellDialog(c, tb)
	md := tb.md
	// 另一栏连续输入时合并排版，预览获得焦点后立即追上当前版本。
	if md != nil && md.loaded && a.mdSharedBuffer(tb) && md.ver != tb.buf.Version() {
		if md.observed != tb.buf.Version() || md.due.IsZero() {
			md.observed = tb.buf.Version()
			md.due = a.now().Add(150 * time.Millisecond)
		}
		if wait := md.due.Sub(a.now()); wait > 0 {
			c.After(wait)
		} else {
			md = a.mdEnsure(tb)
		}
	} else {
		md = a.mdEnsure(tb)
	}
	pane := ui.Column(c).Grow(1).MinWidth(0).MinHeight(0)
	gutter := clamp(pane.Bounds().W*.025, theme.Px(12), theme.Px(32))
	pane.Children(func() {
		if wait := md.demoReady.Sub(a.now()); !md.loaded || wait > 0 {
			if wait > 0 {
				c.After(wait)
			}
			a.mdBanner(c, tb, false, "正在排版 Markdown…", nil)
			return
		}
		if md.failed {
			a.mdBanner(c, tb, true, "未能排版 Markdown，原文未修改。", func() {
				kit.Btn(c, "重试", kit.BtnOpt{Small: true}).OnClick(func() { md.loaded = false })
			})
			return
		}
		if md.notes > 0 && !md.edited && !a.ux.mdNoteOff[tb.id] && md.canEdit(tb) {
			a.mdBanner(c, tb, false, "在所见即所得模式下编辑时，"+itoa(md.notes)+" 个段落的 Markdown 写法可能改变。", func() {
				kit.Btn(c, "知道了", kit.BtnOpt{Variant: kit.BtnGhost, Small: true}).OnClick(func() {
					if a.ux.mdNoteOff == nil {
						a.ux.mdNoteOff = map[string]bool{}
					}
					a.ux.mdNoteOff[tb.id] = true
				})
			})
		}
		a.mdFrontCard(c, tb.id, md.front, 150, gutter)
		if md.segs != nil { // 含表格:正文 + 可编辑网格分段显示
			a.mdSegsView(c, tb, md, gutter)
			return
		}
		if mdShowFormatBar { // 预览不再显示格式条(设计稿 ide-md),快捷键照常生效
			a.mdFormatBar(c, md.doc)
		}
		a.mdApplyReveal(tb, md)
		mdPage(c, gutter).Grow(1).MinHeight(0).Children(func() {
			// 库里 Box.Clip 只裁子元素、不裁自己的 Draw,富文本编辑器是自绘的,滚动后整段会画出自己的矩形
			// (盖住上面的提示条、下面的底部面板),所以套一层不带内边距的裁剪容器。
			ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Clip().Children(func() {
				ed := richtext.EditorBase(c.Key("md-"+tb.id), md.doc, richtext.EditorOptions{
					Label:        "Markdown 文档",
					ReadOnly:     !md.canEdit(tb),
					Placeholder:  "开始写点什么……  # 空格 变标题,- 空格 变列表",
					Font:         a.rtFont(),
					Theme:        a.rtTheme(),
					Spans:        a.rtSpans,
					SpansVersion: 1,
					OnLink:       func(dest string) { a.openDocumentLink(tb, dest) },
					OnKey: func(key ui.Key, mods ui.Modifiers) bool {
						if mods == ui.Cmd && key == ui.KeyV {
							if a.mdTryPasteImage(c, tb, md, nil) {
								return true
							}
						}
						return false
					},
				}).Fill()
				if ed.Changed() {
					a.mdWrite(tb, md)
				}
			})
		})
	})
}

func mdPage(c *ui.Context, gutter float32) ui.Element {
	return ui.Column(c).FillWidth().MinWidth(0).Padding(theme.Px(16), gutter, theme.Px(24), gutter)
}

// mdBanner 显示排版进度、错误或写法规范化提示。
func (a *App) mdBanner(c *ui.Context, tb *ideTab, warn bool, text string, extra func()) {
	t := a.tk
	bg, icon, col := t.Fill1, "info", t.Info
	if warn {
		bg, icon, col = t.WarnSoft, "alert", t.Warn
	}
	ui.Row(c).Key("mdbanner").Padding(6, 12).Gap(8).Shrink(0).AlignItems(ui.Center).Background(bg).BorderWidth(0, 0, 1, 0).BorderColor(t.Bd1).Children(func() {
		kit.Ic(c, icon, kit.S12).TextColor(col)
		ui.Text(c, text).Grow(1).MinWidth(0).FontSize(theme.FsCap).TextColor(t.Tx2).LineHeight(1.5)
		kit.Btn(c, "用源码编辑", kit.BtnOpt{Small: true, Icon: "code"}).OnClick(func() { a.setMdMode(tb, true) })
		if extra != nil {
			extra()
		}
	})
}

// mdShowFormatBar 控制预览顶部的格式条是否显示(默认隐藏,函数保留以便日后恢复)。
const mdShowFormatBar = false

// mdFormatBar 是所见即所得的格式条:行内格式 | 标题 | 列表 / 引用 / 代码块;按钮高亮取自光标所在处的格式。
func (a *App) mdFormatBar(c *ui.Context, doc *richtext.Document) {
	t := a.tk
	f := doc.Formatting()
	ui.Row(c).Height(theme.Px(32)).Shrink(0).PaddingX(10).Gap(1).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(t.Bd1).Children(func() {
		btn := func(key, tip string, on bool, content func(), run func()) {
			b := ui.ButtonBase(c).Key("mdf-" + key).MinWidth(24).Height(theme.Px(24)).PaddingX(5).Radius(t.RSm()).Justify(ui.Center).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).TextColor(t.Tx2).FontSize(theme.Px(12)).Tooltip(tip)
			switch {
			case on:
				b.Background(t.Fill2).TextColor(t.Tx1)
			case b.Hovered():
				b.Background(t.Fill1).TextColor(t.Tx1)
			}
			if b.Clicked() {
				run()
			}
			b.Children(content)
		}
		text := func(s string, w int, italic bool) func() {
			return func() {
				x := ui.Text(c, s).FontWeight(w)
				if italic {
					x.Italic()
				}
			}
		}
		icon := func(n string) func() { return func() { kit.Ic(c, n, kit.S12) } }
		sep := func() { ui.Box(c).Size(1, 14).Margin(0, 4).Background(t.Bd2) }
		on := func(s richtext.FormatState) bool { return s == richtext.FormatOn }
		btn("b", "粗体 ⌘B", on(f.Bold), text("B", 800, false), doc.ToggleBold)
		btn("i", "斜体 ⌘I", on(f.Italic), text("I", 500, true), doc.ToggleItalic)
		btn("s", "删除线 ⇧⌘X", on(f.Strikethrough), text("S", 500, false), doc.ToggleStrikethrough)
		btn("c", "行内代码 ⌘E", on(f.Code), icon("code"), doc.ToggleCode)
		btn("l", "链接:选中文字后点,剪贴板里的网址会作为链接目标 ⌘K", f.Link != "", icon("link"), func() {
			if f.Link != "" {
				doc.SetLink("")
				return
			}
			if u := strings.TrimSpace(c.ReadClipboard()); strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
				doc.SetLink(u)
				return
			}
			a.toast = "先复制一个网址,再选中文字点链接(或选中网址按 ⌘K)"
		})
		sep()
		h := f.Paragraph.Heading
		if f.ParagraphsMixed {
			h = -1
		}
		for n := 1; n <= 3; n++ {
			lv := n
			btn("h"+itoa(lv), "标题 "+itoa(lv), h == lv, text("H"+itoa(lv), 600, false), func() {
				if h == lv {
					doc.SetHeading(0)
				} else {
					doc.SetHeading(lv)
				}
			})
		}
		sep()
		lk := f.Paragraph.List
		if f.ParagraphsMixed {
			lk = richtext.NoList
		}
		btn("ul", "无序列表", lk == richtext.Bullets, icon("list"), func() { doc.ToggleList(richtext.Bullets) })
		btn("ol", "有序列表", lk == richtext.Numbers, text("1.", 500, false), func() { doc.ToggleList(richtext.Numbers) })
		btn("td", "任务列表", lk == richtext.Tasks, icon("todo"), func() { doc.ToggleList(richtext.Tasks) })
		btn("q", "引用", f.Paragraph.Quote && !f.ParagraphsMixed, icon("quote"), doc.ToggleQuote)
		btn("cb", "代码块", f.Paragraph.CodeBlock && !f.ParagraphsMixed, text("{ }", 500, false), doc.ToggleCodeBlock)
		ui.Spacer(c).Grow(1)
		ui.Text(c, "# 空格 · - 空格 · ``` 即时生效").FontSize(theme.FsMicro).TextColor(t.Tx4).SingleLine().Shrink(1)
	})
}

// langName 是面包屑条右侧的语言名(按扩展名,认不出就不显示)。
func langName(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".markdown", ".mdc":
		return "Markdown"
	case ".rs":
		return "Rust"
	case ".go":
		return "Go"
	case ".ts", ".tsx":
		return "TypeScript"
	case ".js", ".jsx", ".mjs":
		return "JavaScript"
	case ".py":
		return "Python"
	case ".json":
		return "JSON"
	case ".toml":
		return "TOML"
	case ".yaml", ".yml":
		return "YAML"
	case ".sh", ".zsh":
		return "Shell"
	case ".html":
		return "HTML"
	case ".css":
		return "CSS"
	case ".txt":
		return "纯文本"
	}
	return ""
}
