package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"gode/internal/theme"
)

// mdPreviewFontSize 是 Markdown 正文与可编辑预览共用的字号，随界面字号和阅读字号偏好变化。
func (a *App) mdPreviewFontSize() float32 { return theme.FsRead * a.ChatFontScale() }

// mdTheme 把设计稿的 Markdown 样式映射成 markdown.Theme，正文使用阅读字号，h3 与行内代码按相对比例缩放。
func (a *App) mdTheme() *markdown.Theme {
	t := a.tk
	th := markdown.DefaultTheme(t.UITheme())
	th.FontSize = a.mdPreviewFontSize()
	th.LineHeight = 1.65
	th.Text, th.Strong, th.Muted = t.Tx1, t.Tx1, t.Tx3
	th.Link = t.AcTx
	th.CodeFont = theme.CodeFont() // 行内代码与代码块用同一条代码字体链(设置 → 编辑器 → 字体)
	th.CodeSize = 11.5 / theme.FsRead
	// 行内代码跟随主题强调色(设计稿 .md code):字色 AcTx,底色强调色 11%。
	th.Code, th.CodeBackground = a.inlineCodeColors()
	th.BlockSpacing = .46
	th.ItemSpacing = .08
	th.ListIndent = 1.4
	th.Headings[2] = markdown.HeadingStyle{Size: 14.0 / theme.FsRead, Weight: 650, Top: .6, Bottom: .3}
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
	// 缓存键含强调色:行内代码与链接都取强调色,只改强调色(主题不变)也要重建。
	key := a.pal.ID + "|" + itoa(a.prefs.Int(pFontScale, 100)) + "|" + fmt.Sprint(a.tk.Ac) + "|" + theme.CodeFont()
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
