package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

type tableCellDetail struct {
	value string
	open  bool
}

func tableHoverText(value string) string {
	end, lines := len(runePrefix(value, 320)), 1
	for offset, char := range value[:end] {
		if char == '\n' || char == '\r' && (offset+1 == len(value) || value[offset+1] != '\n') {
			if lines == 6 {
				end = offset
				break
			}
			lines++
		}
	}
	if end < len(value) {
		return value[:end] + "…\n右键可查看单元格全文"
	}
	return value
}

func (a *App) tableCellTooltip(c *ui.Context, anchor ui.Element, value string) {
	a.wrappedTooltip(c, anchor.Description("右键可查看单元格全文"), func() string { return tableHoverText(value) })
}

func (tab *ideTab) showCellDetail(value string) {
	tab.cellDetail = &tableCellDetail{value: value, open: true}
	viewLog.Info("查看单元格全文")
}

func (a *App) cellDetailItem(menu *ui.Menu, tab *ideTab, value string) {
	if menuItem(menu, "查看单元格全文").Disabled(value == "").Chosen() {
		tab.showCellDetail(value)
	}
}

func (a *App) tableCellDialog(c *ui.Context, tab *ideTab) {
	detail := tab.cellDetail
	if detail == nil {
		return
	}
	width, height := c.Size()
	ui.DialogBase(c.Key("table-cell-detail-"+tab.id), &detail.open, func(backdrop, panel ui.Element) {
		backdrop.Background(a.tk.Scrim).Justify(ui.Center).AlignItems(ui.Center)
		panel.Column().Width(min(theme.Px(560), max(1, width-24))).Padding(14, 16).Gap(8).
			Background(a.tk.Raised).Radius(a.tk.RLg()).Border(1, a.tk.Bd2).Label("单元格全文").Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "单元格全文").Grow(1).FontWeight(600)
				if len(detail.value) <= previewPartBytes {
					kit.Btn(c, "复制全文", kit.BtnOpt{Small: true}).OnClick(func() { a.copyOut(detail.value, "单元格全文") })
				}
				kit.Btn(c, "关闭", kit.BtnOpt{Small: true}).OnClick(func() { detail.open = false })
			})
			kit.VScroll(c).MinHeight(0).MaxHeight(min(theme.Px(420), height*.65)).Children(func() {
				a.previewTableText(c, detail.value, false)
			})
		})
	})
	if !detail.open {
		tab.cellDetail = nil
	}
}
