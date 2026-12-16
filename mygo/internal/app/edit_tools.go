package app

import (
	"path"
	"strings"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
)

// 编辑器面包屑条右侧的工具(设计稿 ide-md):Markdown 的视图分段、自动换行、格式化、语言与编码。
// 自动换行与格式化对 diff 标签同样可用(见 ide_diff.go 顶部条)。

// toggleWrap 切换「自动换行」偏好(代码编辑器与差异视图共用,设置里同一个键)。
func (a *App) toggleWrap() {
	on := !a.prefs.Bool(pEdWrap, false)
	if on {
		a.prefs.Set(pEdWrap, true)
	} else {
		a.prefs.Reset(pEdWrap)
	}
	if on {
		a.toast = "已开启自动换行"
	} else {
		a.toast = "已关闭自动换行"
	}
	uxLog.Info("切换自动换行", "开", on)
	if tb := a.ide.cur(); tb != nil && tb.st != nil {
		a.applyEditorPrefs(tb)
	}
}

// crumbTools 画面包屑条右侧的一组工具。
// mdModeSeg 是 Markdown 标签的「预览 | 源码」分段:放在面包屑行右侧、换行 / 格式化图标与语言 / 编码之间。
func (a *App) mdModeSeg(c *ui.Context, tb *ideTab) {
	on := 0
	if a.mdSource(tb) {
		on = 1
	}
	if choice := kit.Seg(c, []kit.SegItem{{Text: "预览", Tip: "预览 Markdown，保留段内换行"}, {Text: "源码", Tip: "显示 Markdown 原文"}}, on, kit.SegOpt{Key: "md-view"}); choice >= 0 && choice != on {
		a.setMdMode(tb, choice == 1)
	}
}

func (a *App) crumbTools(c *ui.Context, tb *ideTab) {
	t := a.tk
	ui.Row(c).Shrink(0).Gap(2).AlignItems(ui.Center).Children(func() {
		md := tb.buf != nil && isMarkdownFile(tb.path)
		src := a.mdSource(tb)
		if !md || src { // 所见即所得里文字本来就按宽度折行,换行开关只对源码有意义
			wrap := a.prefs.Bool(pEdWrap, false)
			tip := "自动换行 ⌥Z"
			if wrap {
				tip = "关闭自动换行 ⌥Z"
			}
			if kit.Ib(c, "wrap", kit.IbOpt{Small: true, On: wrap, Tip: tip}).Clicked() {
				a.toggleWrap()
			}
		}
		if tb.buf != nil && tb.virt == "" && (!md || src) {
			if kit.Ib(c, "align", kit.IbOpt{Small: true, Tip: "格式化文档 ⇧⌥F"}).Clicked() {
				a.formatDoc()
			}
		}
		if ext := strings.ToLower(path.Ext(tb.path)); tb.viewer == "" && tb.buf != nil && tb.virt == "" && (ext == ".csv" || ext == ".tsv") {
			a.tableTextSeg(c, tb) // csv / tsv 的源码标签:切回「预览」就是表格查看器
			ui.Box(c).Size(6, 1)
		}
		if md {
			if src && kit.Ib(c, "cols", kit.IbOpt{Small: true, Tip: "并排预览 Markdown"}).Clicked() {
				a.splitMarkdown(tb)
			}
			a.mdModeSeg(c, tb) // 在换行 / 格式化图标右边、语言 / 编码左边:右侧文字固定,图标增减只改变分段左边,分段不会跳
			ui.Box(c).Size(6, 1)
		}
		if a.wsNarrowMM(tb) { // 中档(<600)起收起面包屑右侧的语言 / 编码
			return
		}
		if l := langName(tb.path); l != "" {
			ui.Text(c, l).TextColor(t.Tx4).Margin(0, 0, 0, 6)
		}
		ui.Text(c, tb.encoding.label()).TextColor(t.Tx4).Margin(0, 0, 0, 4)
	})
}
