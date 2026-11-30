package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/theme"
)

func (a *App) windowsTitlebar(c *ui.Context) {
	bar := c.TitleBar()
	height := max(theme.HBar, bar.Height)
	width := (a.winW - bar.Right) / theme.UIScale()
	small := width < 340
	gap := float32(8)
	if small {
		gap = 4
	}
	row := ui.Row(c).Height(height).Padding(0, bar.Right+6, 0, 8).Gap(gap).AlignItems(ui.Center).Shrink(0)
	if a.tk.Scheme.ID != "b" {
		row.BorderWidth(0, 0, 1, 0).BorderColor(a.tk.Bd2)
	}
	row.Children(func() {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
			a.titleNav(c, small)
			a.windowsTitleMenus(c, width < 800, small)
			if width >= 470 {
				a.titleHistory(c)
			}
		})
		leadDrag := ui.Row(c).Grow(1).Basis(0).MinWidth(0).FillHeight().AlignItems(ui.Center).DragWindow()
		if width >= 800 {
			leadDrag.Clip().Children(func() { a.crumb(c) })
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
			if width < 1040 {
				a.titleSearch(c, small)
			} else {
				a.cmdk(c)
			}
			a.titleTools(c, small)
		})
	})
}
