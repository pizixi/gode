package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
)

func (a *App) overlayLayer(c *ui.Context) {
	show := a.screen == ScreenWork && a.useSideDrawer() && a.sideOpen
	if !show {
		a.sideOvlAt = time.Time{}
		return
	}
	if a.sideOvlAt.IsZero() {
		a.sideOvlAt = kit.Now()
	}
	ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Background(a.tk.Scrim).
		OnClick(func() { a.sideOpen = false }).Children(func() {
		drawer := ui.Column(c).Absolute().Left(0).Top(0).Bottom(0).Width(a.sideW()).
			Background(a.tk.Chrome).BorderWidth(0, 1, 0, 0).BorderColor(a.tk.Bd2).OnClick(func() {})
		kit.DrawerSlide(drawer, a.sideOvlAt, false, a.frameSoon)
		drawer.Children(func() { a.sideContent(c) })
	})
}
