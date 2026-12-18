package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"gode/internal/theme"
)

const (
	mdTextLineHeight float32 = 1.65
	mdCodeLineHeight float32 = 1.55
	mdListIndentEm   float32 = 2.8 // 以正文字号为单位，给三位序号、句点和间距留位
)

// mdPreviewFontSize 是正文、列表序号和代码共用的字号，随界面大小与预览字号变化。
func (a *App) mdPreviewFontSize() float32 { return theme.FsRead * a.ChatFontScale() }

// mdTheme 把设计稿的 Markdown 样式映射成 markdown.Theme。
func (a *App) mdTheme() *markdown.Theme {
	t := a.tk
	th := markdown.DefaultTheme(t.UITheme())
	th.FontSize = a.mdPreviewFontSize()
	th.LineHeight = mdTextLineHeight
	th.Text, th.Strong, th.Muted = t.Tx1, t.Tx1, t.Tx3
	th.Link = t.AcTx
	th.CodeFont = theme.CodeFont() // 行内代码与代码块用同一条代码字体链(设置 → 编辑器 → 字体)
	th.CodeSize, th.InlineCodeSize = 1, 1
	th.CodeLineHeight = mdCodeLineHeight
	// 行内代码跟随主题强调色(设计稿 .md code):字色 AcTx,底色强调色 11%。
	th.Code, th.CodeBackground = a.inlineCodeColors()
	th.BlockSpacing = .46
	th.ItemSpacing = .08
	th.ListIndent = mdListIndentEm
	th.Headings[2] = markdown.HeadingStyle{Size: 1, Weight: 650, Top: .6, Bottom: .3}
	th.CodeBlockBackground = t.Sunken
	th.CodeBlockBorder = t.Bd1
	th.CodeBlockRadius = t.RMd()
	th.QuoteBar = t.Bd3
	th.QuoteText = t.Tx2
	th.TableBorder = t.Bd1
	th.TableHeader = t.Fill1                                                  // 设计稿 .md th:表头底 fill-1
	th.TableCellPadding = [2]float32{10.0 / theme.FsRead, 5.0 / theme.FsRead} // 设计稿 .md td:5px 10px
	return th
}

// inlineCodeColors 返回行内代码的字色与底色:都取自当前主题的强调色,换主题 / 换强调色自动跟随。
func (a *App) inlineCodeColors() (fg, bg ui.Color) {
	t := a.tk
	return t.AcTx, t.Ac.Alpha(.11)
}

// mdOptions 缓存 Markdown 预览的选项。
func (a *App) mdOptions() *markdown.Options {
	// 实际字号包含界面和预览两种缩放，单元格与整篇排版共用这份缓存键。
	key := fmt.Sprintf("%s|%g|%v|%s", a.pal.ID, a.mdPreviewFontSize(), a.tk.Ac, theme.CodeFont())
	if a.md == nil || a.mdThemeKey != key {
		a.mdThemeKey = key
		opts := &markdown.Options{Theme: a.mdTheme(), OnLink: a.openMdLink, LinkMenu: a.linkMenu, HTML: a.mdHTMLBlock}
		if a.proj != "" {
			opts.LoadImage = markdown.FileImages(a.proj)
		} else if a.ide.fs != nil {
			opts.LoadImage = markdown.FileImages(a.ide.fs.Abs(""))
		}
		a.md = opts
		a.hookMDFold(a.md)
	}
	return a.md
}
