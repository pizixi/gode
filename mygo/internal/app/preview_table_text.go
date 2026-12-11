package app

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/tabular"
	"gode/internal/theme"
)

func (tab *ideTab) showsTableGrid() bool {
	return !tab.tableFull && (tab.md == nil || !tab.md.largeTable)
}

func (a *App) previewTableMode(c *ui.Context, tab *ideTab) {
	if tab.md != nil && tab.md.largeTable {
		ui.Text(c, "全文 · 表格较大，不构建网格").TextColor(a.tk.Tx3).FontSize(theme.FsCap)
		return
	}
	selected := 0
	if !tab.showsTableGrid() {
		selected = 1
	}
	items := []kit.SegItem{{Text: "表格", Tip: "显示网格，悬停可阅读长字段"}, {Text: "全文", Tip: "切换为全文阅读"}}
	if choice := kit.Seg(c, items, selected, kit.SegOpt{Key: "preview-table-mode"}); choice >= 0 && choice != selected {
		a.setPreviewGrid(tab, choice == 0)
	}
}

func (a *App) setPreviewGrid(tab *ideTab, grid bool) {
	if md := tab.md; md != nil {
		grid = grid && !md.largeTable
		if !grid {
			a.mdRunPend(tab, md)
			for _, segment := range md.segs {
				segment.tbl = nil
			}
			md.tblEdit, md.tblFocus, md.tblHad = "", "", false
		}
		md.reader = nil
	}
	if view := tab.vw; view != nil && !grid {
		for _, table := range view.tvs {
			table.low = nil
		}
		if table := view.tvs[view.sheet]; table != nil && table.sel.Len() == 1 {
			for row := range table.sel.All() {
				view.record = max(0, row-table.start)
			}
		}
	}
	tab.tableFull = !grid
	viewLog.Info("切换表格显示", "网格", grid)
}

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
				label.Font(theme.CodeFont())
			}
		})
	})
}

func (a *App) tableRecordView(c *ui.Context, tab *ideTab, sheet *tabular.Sheet) {
	view := tab.vw
	start := 0
	if !view.noHeader && len(sheet.Rows) > 0 {
		start = 1
	}
	count := len(sheet.Rows) - start
	view.record = max(0, min(view.record, count-1))
	if count > 0 {
		a.viewerBar(c, func() {
			kit.Btn(c, "上一条", kit.BtnOpt{Small: true, Disabled: view.record == 0}).OnClick(func() { view.record = max(0, view.record-1) })
			ui.Text(c, "第 "+itoa(view.record+1)+" / "+itoa(count)+" 条").FontSize(theme.FsCap).SingleLine()
			kit.Btn(c, "下一条", kit.BtnOpt{Small: true, Disabled: view.record+1 == count}).OnClick(func() { view.record = min(count-1, view.record+1) })
		}, func() {
			ui.TextInputBase(c.Key("record-jump"), &view.recordJump).Label("跳到记录").Placeholder("跳到记录").Width(76).OnSubmit(func() {
				number, err := strconv.Atoi(strings.TrimSpace(view.recordJump))
				if err != nil || number < 1 || number > count {
					a.toast = "请输入 1 至 " + itoa(count) + " 的记录号"
					return
				}
				view.record, view.recordJump = number-1, ""
			})
		})
	}
	row := start + view.record
	key := "record-" + tab.id + "-" + itoa(view.sheet) + "-" + itoa(row)
	kit.VScroll(c).Key(key).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Padding(10, 16).MinWidth(0).Gap(8).Children(func() {
			if sheet.Truncated {
				ui.Text(c, "仅载入前 "+itoa(tabular.MaxRows)+" 行、前 "+itoa(tabular.MaxCols)+" 列").TextColor(a.tk.Warn)
			}
			if view.note != "" {
				ui.Text(c, view.note).TextColor(a.tk.Warn)
			}
			if count == 0 {
				message := "这张表是空的"
				if start != 0 {
					message = "只有表头，没有数据记录"
				}
				ui.Text(c, message).TextColor(a.tk.Tx3)
			}
			for col := 0; col < sheet.Cols; col++ {
				name := sheet.Cell(0, col)
				if start == 0 || name == "" {
					name = tabular.ColName(col)
				}
				ui.Column(c).Key(col).MinWidth(0).Gap(3).Children(func() {
					if len(name) > previewPartBytes {
						a.previewTableText(c, name, false)
					} else {
						ui.Text(c, name).FontSize(theme.FsCap).FontWeight(600).TextColor(a.tk.Tx3)
					}
					if count > 0 {
						if value := sheet.Cell(row, col); value != "" {
							a.previewTableText(c, value, false)
						} else {
							ui.Text(c, "（空）").FontSize(theme.FsCap).TextColor(a.tk.Tx4)
						}
					}
				})
			}
		})
	})
}
