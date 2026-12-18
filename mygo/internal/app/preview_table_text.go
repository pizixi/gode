package app

import (
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

const previewPartBytes = 4096

func previewPart(text string, part int) (string, int) {
	count := max(1, (len(text)+previewPartBytes-1)/previewPartBytes)
	part = min(max(part, 0), count-1)
	boundary := func(offset int) int {
		offset = min(offset, len(text))
		for offset > 0 && offset < len(text) && !utf8.RuneStart(text[offset]) {
			offset--
		}
		return offset
	}
	return text[boundary(part*previewPartBytes):boundary((part+1)*previewPartBytes)], count
}

func (a *App) previewTableText(c *ui.Context, text string, source bool) {
	box := ui.Column(c).MinWidth(0).Shrink(0).Gap(4)
	if source {
		box.Padding(8, 10).Background(a.tk.Fill1).Border(1, a.tk.Bd1).Radius(a.tk.RSm())
	}
	box.Children(func() {
		shown := text
		if len(text) > previewPartBytes {
			part := ui.Local(box, "part", func() int { return 0 })
			var count int
			shown, count = previewPart(text, *part)
			*part = min(*part, count-1)
			ui.Row(c).Wrap().Gap(5).AlignItems(ui.Center).Children(func() {
				kit.Btn(c, "上一段", kit.BtnOpt{Small: true, Disabled: *part == 0}).OnClick(func() { *part = max(0, *part-1) })
				ui.Text(c, itoa(*part+1)+" / "+itoa(count)).FontSize(theme.FsCap).TextColor(a.tk.Tx3)
				kit.Btn(c, "下一段", kit.BtnOpt{Small: true, Disabled: *part+1 == count}).OnClick(func() { *part = min(count-1, *part+1) })
				kit.Btn(c, "复制全文", kit.BtnOpt{Small: true}).OnClick(func() { a.copyOut(text, "全文") })
			})
		}
		ui.Column(c).MinWidth(0).Selectable().Children(func() {
			label := ui.Text(c, shown).MinWidth(0).FontSize(theme.FsRead).LineHeight(1.5).TextColor(a.tk.Tx1)
			if source {
				label.Font(theme.CodeFont()).FontSize(a.mdPreviewFontSize()).LineHeight(mdCodeLineHeight)
			}
		})
	})
}
