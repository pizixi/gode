package app

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"gode/internal/kit"
	"gode/internal/theme"
)

// 长输出限高折叠:超过 12 行限高 196px 内部滚动,展开后上限 480px,运行中贴底跟随。

const (
	foldLineCap   = 12
	foldMaxH      = 196
	foldExpandMax = 480
)

func foldKey(prefix, id string) string { return prefix + ":" + id }

func (a *App) foldExpanded(key string) bool {
	return a.folds[key]
}

func (a *App) setFold(key string, on bool) {
	if a.folds == nil {
		a.folds = map[string]bool{}
	}
	if on {
		a.folds[key] = true
	} else {
		delete(a.folds, key)
	}
}

// foldScroll 取(必要时新建)某个折叠正文的滚动状态。运行中的输出默认贴底,
// 用户上滚后不再拉回,滚回底部(8px 内)自动恢复贴底。
func (a *App) foldScroll(key string, live bool) *ui.ScrollState {
	if a.foldSt == nil {
		a.foldSt = map[string]*ui.ScrollState{}
	}
	st := a.foldSt[key]
	if st == nil {
		st = &ui.ScrollState{}
		if live {
			st.Y = math.MaxFloat32
		}
		a.foldSt[key] = st
	}
	if live && st.Y >= st.MaxY-8 {
		st.Y = math.MaxFloat32
	}
	return st
}

// foldBody 渲染可折叠的等宽正文;live 为真时展开区滚到底。
func (a *App) foldBody(c *ui.Context, key, full string, live bool, mono bool, copy func()) {
	a.foldBodyHL(c, key, full, live, mono, copy, nil)
}

// foldBodyHL 同 foldBody,多一个 lines:已按语言着色的逐行 span(围栏代码块用);
// 为 nil 或行数不够时,那一行退回命令 / 输出的通用着色(路径、错误、URL 等)。
func (a *App) foldBodyHL(c *ui.Context, key, full string, live bool, mono bool, copy func(), hl [][]ui.Span) {
	t := a.tk
	lines := strings.Split(strings.TrimRight(full, "\n"), "\n")
	n := len(lines)
	if n == 0 {
		return
	}
	exp := a.foldExpanded(key)
	needFold := n > foldLineCap && !exp
	maxH := foldExpandMax
	show := lines
	if needFold {
		maxH = foldMaxH
		show = lines[:foldLineCap]
	}
	// 滚动位置必须跨帧保留:原先每帧 new 一个 ScrollState 再 TrackScroll,容器每帧都被拉回顶部,
	// 滚轮在代码块里「滚不动 / 弹回去」,到底了也传不到外层。
	st := a.foldScroll(key, live)
	// 围栏代码块在 Markdown 里,选区由 Markdown 视图统一管;命令 / 输出卡自己带选区(拖选、双击选词、⌘C)。
	own := !strings.HasPrefix(key, "cb:")
	// 只创建一个元素:先建 Column 再换成 Scroll 会让同一个键注册两次(同父下重复键 panic)。
	inner := func() {
		body := ui.Column(c).Padding(6, 10).Gap(0)
		if strings.HasPrefix(key, "cb:") {
			body.Padding(8, 12) // 围栏代码块的内边距(参照 BaoCode 8 / 12)
		}
		if own {
			body.Selectable()
		}
		body.Children(func() {
			wrap := a.wsNarrow()
			size := a.mdPreviewFontSize()
			lineHeight := mdTextLineHeight
			if mono {
				lineHeight = mdCodeLineHeight
			}
			for i, ln := range show {
				var row ui.Element
				if wrap {
					row = ui.Row(c).Key(i).MinHeight(size * lineHeight).AlignItems(ui.Start)
				} else {
					row = ui.Row(c).Key(i).Height(size * lineHeight).AlignItems(ui.Center)
				}
				row.FontSize(size).LineHeight(lineHeight)
				if mono {
					sp := a.codeLineSpans(hl, i, ln, size)
					row.Children(func() {
						if wrap {
							ui.RichText(c, sp...).Grow(1).MinWidth(0)
						} else {
							ui.RichText(c, sp...).NoWrap().Clip()
						}
						if live && i == len(show)-1 && !needFold {
							kit.Caret(c)
						}
					})
				} else {
					row.Children(func() { ui.Text(c, ln).TextColor(t.Tx1) })
				}
			}
		})
	}
	if needFold || exp {
		if a.wsNarrow() {
			kit.VScroll(c).TrackScroll(st).MaxHeight(float32(maxH)).Key("foldout-" + key).Children(inner)
		} else {
			kit.XYScroll(c).TrackScroll(st).MaxHeight(float32(maxH)).Key("foldout-" + key).Children(inner)
		}
	} else {
		ui.Column(c).Key("foldout-" + key).Children(inner)
	}
	if n > foldLineCap {
		ui.Row(c).Height(theme.Px(26)).PaddingX(10).Gap(8).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(t.Bd1).Children(func() {
			label := "展开全部"
			if exp {
				label = "收起"
			}
			kit.Btn(c, label, kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(func() {
				a.setFold(key, !exp)
			})
			if copy != nil {
				kit.Btn(c, "复制", kit.BtnOpt{Small: true, Variant: kit.BtnGhost, Icon: "copy"}).OnClick(copy)
			}
		})
	}
}

// hookMDFold 给 markdown.Options 装上代码块折叠。
func (a *App) hookMDFold(o *markdown.Options) {
	prev := o.CodeBlock
	o.CodeBlock = func(c *ui.Context, b *markdown.CodeBlockView) {
		if isMermaidInfo(b.Info) {
			a.foldMermaidBlock(c, b, nil)
			return
		}
		if prev != nil {
			prev(c, b)
			return
		}
		t := a.tk
		lang := mdCodeLang(b.Info)
		hl := a.mdCodeLines(lang, b.Code(), a.mdPreviewFontSize(), b.Open)
		// 参照 BaoCode:纯文本块没有标题栏,复制钮悬停时浮在右上角;带语言的块有一条标题栏(语言名 + 悬停才出现的复制钮)
		box := ui.Column(c).Background(t.Sunken).Clip()
		hov := box.Hovered()
		plain := codeBlockPlain(b.Info)
		box.Children(func() {
			if !plain {
				ui.Row(c).Height(theme.Px(26)).PaddingX(12).PaddingEnd(6).Gap(6).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(t.Bd1).Children(func() {
					ui.Text(c, codeBlockLang(b.Info)).FontSize(theme.FsCap).TextColor(t.Tx3).SingleLine().Grow(1)
					if hov {
						b.CopyButton(c)
					}
				})
			}
			a.foldBodyHL(c, foldKey("cb", itoa(b.Index)), bodyTrim(b.Code()), false, true, func() {
				a.copyOut(b.Code(), "代码")
			}, hl)
			if plain && hov {
				ui.Row(c).Absolute().Top(5).Right(6).Background(t.Sunken).Radius(t.RSm()).Children(func() { b.CopyButton(c) })
			}
		})
	}
}

// codeLineSpans 取第 i 行的着色:有语言着色用它,否则按命令 / 输出的通用规则。
func (a *App) codeLineSpans(hl [][]ui.Span, i int, ln string, size float32) []ui.Span {
	if i < len(hl) {
		return hl[i]
	}
	return a.termLineSz(ln, size)
}

// codeBlockLang 取围栏信息串的第一个词作语言名(```python title="a.py" → python)。
func codeBlockLang(info string) string {
	if f := strings.Fields(info); len(f) > 0 {
		return f[0]
	}
	return ""
}

// codeBlockPlain 报告围栏代码块是否「纯文本」(没写语言或写的是 text / txt / plaintext):这种块不画标题栏。
func codeBlockPlain(info string) bool {
	switch strings.ToLower(codeBlockLang(info)) {
	case "", "text", "txt", "plaintext":
		return true
	}
	return false
}

func bodyTrim(s string) string { return strings.TrimRight(s, "\n") }
