package app

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/kit"
	"gode/internal/theme"
)

type mdLanguagePicker struct {
	segment *mdSeg
	query   string
	focused bool
}

type mdLanguageOption struct {
	name, tag string
}

// 限定为单个标记，避免把输入解释成围栏、附加属性或另起一行的 Markdown。
var mdLanguageTag = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_+#.-]{0,47}$`)

func mdLanguageOptions(query string) []mdLanguageOption {
	query = strings.TrimSpace(query)
	q := strings.ToLower(query)
	if q != "" && !strings.Contains("纯文本", q) && !mdLanguageTag.MatchString(query) {
		return nil
	}
	known := mdCodeLang(q)
	var exact, partial []mdLanguageOption
	if q == "" || strings.Contains("纯文本", q) || codeBlockPlain(q) {
		exact = append(exact, mdLanguageOption{name: "纯文本"})
	}
	for _, lang := range editor.Languages() {
		if lang.Tokenizer == nil {
			continue
		}
		tag := strings.ToLower(lang.Name)
		opt := mdLanguageOption{name: lang.Name, tag: tag}
		switch {
		case known == lang:
			opt.tag = q
			exact = append(exact, opt)
		case strings.Contains(tag, q):
			partial = append(partial, opt)
		}
	}
	if strings.Contains("mermaid", q) {
		partial = append(partial, mdLanguageOption{name: "Mermaid", tag: "mermaid"})
	}
	if known == nil && !codeBlockPlain(q) && q != "mermaid" && mdLanguageTag.MatchString(query) {
		partial = append(partial, mdLanguageOption{name: "使用 " + query, tag: query})
	}
	return append(exact, partial...)
}

// 只改语言本身。清空带参数的语言时用 text 占位，避免首个参数变成语言名。
func (a *App) mdSetCodeLanguage(tab *ideTab, md *mdState, s *mdSeg, tag string) {
	if !md.canEdit(tab) || !s.code || tag != "" && !mdLanguageTag.MatchString(tag) {
		return
	}
	f, ok := mdParseFence(s.raw)
	if !ok {
		a.toast = "无法识别代码围栏，请切到源码编辑"
		return
	}
	old := s.raw[f.langStart:f.langEnd]
	if old == tag || tag == "" && codeBlockPlain(old) {
		return
	}
	// 在列表中重选当前语言，保留原始别名和大小写。
	if current := mdCodeLang(old); current != nil && strings.EqualFold(current.Name, tag) {
		return
	}
	tail := strings.TrimSpace(s.raw[f.langEnd:f.body])
	if tag == "" && (tail != "" || s.raw[f.langStart-1] == '.') {
		tag = "text"
	}
	text := tag
	if old == "" && tail != "" && !strings.HasPrefix(tail, "}") {
		text += " "
	}
	if !a.mdEditBlock(tab, md, s, editor.Edit{Start: f.langStart, End: f.langEnd, Text: text}) {
		return
	}
	if s.codeEdit != nil {
		s.codeEdit.language = tag
		s.codeEdit.view.Buffer.SetLanguage(mdCodeLang(tag))
	}
	md.undoBlock, md.undoVersion = s, md.ver
	uxLog.Info("修改 Markdown 代码块语言", "path", tab.path)
	a.frameSoon()
}

func (a *App) mdUndoButton(c *ui.Context, tab *ideTab, md *mdState, s *mdSeg, tip string) {
	if md.undoBlock != s || md.ver != md.undoVersion || !md.canEdit(tab) {
		return
	}
	if kit.Btn(c, "撤销", kit.BtnOpt{Small: true, Variant: kit.BtnGhost, Tip: tip}).Clicked() && tab.buf.Undo() {
		md.loaded = false
		uxLog.Info("撤销 Markdown 区块修改", "path", tab.path)
		a.frameSoon()
	}
}

func (a *App) mdLanguageButton(c *ui.Context, tab *ideTab, md *mdState, s *mdSeg, label string) {
	t := a.tk
	p := md.language
	if p == nil || p.segment != s {
		button := ui.ButtonBase(c.Key("md-language")).Height(theme.Px(22)).PaddingX(6).Gap(4).
			MinWidth(0).MaxWidth(theme.Px(180)).Radius(t.RSm()).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Label("修改代码块语言").Tooltip("修改代码块语言")
		if button.Hovered() {
			button.Background(t.Fill2)
		}
		button.Children(func() {
			ui.Text(c, label).MinWidth(0).SingleLine().FontSize(theme.FsCap).TextColor(t.Tx2).FontWeight(500)
			kit.Ic(c, "chevD", kit.S12).Shrink(0).TextColor(t.Tx3)
		})
		if button.Clicked() {
			md.language = &mdLanguagePicker{segment: s}
			a.frameSoon()
		}
		ui.Box(c).Grow(1)
		a.mdUndoButton(c, tab, md, s, "撤销语言修改")
		return
	}

	combo := ui.ComboboxBase(c.Key("md-language-search"), &p.query)
	in := combo.Input.Label("代码块语言").Placeholder("搜索或输入语言").AutoComplete(ui.AutoCompleteList).
		Width(theme.Px(160)).MinWidth(0).Height(theme.Px(22)).PaddingX(6).FontSize(theme.FsCap).
		Background(t.BG).Border(1, t.Ac).Radius(t.RSm()).FocusRing(false)
	if !p.focused {
		in.Focus()
		combo.SetOpen(true)
		p.focused = true
	}
	ui.Box(c).Grow(1)
	combo.Popup(func(panel ui.Element) {
		a.popPanel(panel, theme.Px(224)).Margin(4, 0, 0, 0)
		kit.VScroll(c).MaxHeight(theme.Px(216)).Children(func() {
			options := mdLanguageOptions(p.query)
			if len(options) == 0 {
				ui.Text(c, "请输入单个语言标记，最多 48 个字符").Padding(6, 8).FontSize(theme.FsCap).TextColor(t.Tx3)
			}
			for _, opt := range options {
				item := combo.Item(opt.tag).Height(theme.Px(26)).Shrink(0).AlignItems(ui.Center).Gap(6).PaddingX(8).Radius(t.RSm())
				if item.Highlighted() {
					item.Background(t.AcSoft).TextColor(t.AcTx)
				}
				item.Children(func() {
					ui.Text(c, opt.name).Grow(1).MinWidth(0).SingleLine()
					if opt.name == label || opt.tag == label {
						kit.Ic(c, "check", kit.S12).TextColor(t.AcTx)
					}
				})
			}
		})
	})
	if tag, chosen := combo.Chosen(); chosen {
		a.mdSetCodeLanguage(tab, md, s, tag)
	}
	if !combo.Open() {
		md.language = nil
		a.frameSoon()
	}
}
