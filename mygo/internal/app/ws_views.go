package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

func (a *App) virtView(c *ui.Context, tab *ideTab) {
	switch tab.virt {
	case vConflict:
		a.conflictView(c, tab)
	case vGraph:
		a.graphView(c)
	}
}

func (a *App) wsHead(c *ui.Context, icon string, iconColor ui.Color, title string, left, right func()) {
	ui.Row(c).Height(theme.Px(36)).Shrink(0).PaddingX(12).Gap(8).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(a.tk.Bd1).Children(func() {
		kit.Ic(c, icon, kit.S12).TextColor(iconColor)
		ui.Text(c, title).FontWeight(500).SingleLine().Shrink(1)
		if left != nil {
			left()
		}
		ui.Spacer(c).Grow(1)
		if right != nil {
			right()
		}
	})
}
