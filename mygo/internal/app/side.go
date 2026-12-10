package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
)

const sideContentInset = 6

var navs = []struct{ id, icon, name, shortcut string }{
	{"files", "folder", "文件", "goFiles"}, {"search", "search", "搜索", "goSearch"}, {"scm", "branch", "源代码管理", "goScm"},
}

func (a *App) sideWidth() float32 {
	if a.tk.Scheme.ID == "c" {
		return 212
	}
	return theme.WSide
}

func (a *App) side(c *ui.Context) {
	t := a.tk
	width := a.sideW()
	inline := a.sideOpen && !a.useSideDrawer()
	col := ui.Column(c).Key("side").Shrink(0).ClipX().Transition(noMotion)
	actual := a.sideOpenFactor(col, inline) * width
	col.Width(actual)
	col.Opacity(col.AnimateWith("op", map[bool]float32{true: 1, false: 0}[inline], kit.DurFast, kit.EaseCSS))
	a.syncNavSwap()
	a.syncNavDrop()
	if actual < .5 || a.useSideDrawer() && a.sideOpen {
		return
	}
	col.Children(func() {
		if inline {
			a.resizeHandle(c, lySide, "r", width, a.sideWidth(), 180, 420, func(value float32) { a.ly.side = value })
		}
		inner := ui.Column(c).Width(width).Grow(1).MinHeight(0)
		if a.customWindowBackground() {
			inner.Background(t.Chrome.Alpha(.28))
		} else if t.Glass() {
			inner.Material(kit.GlassPane(kit.ClaritySidebar, t.Tone().SideTint)).Width(max(0, width-t.Scheme.GapPane))
			if t.Scheme.ID == "b" {
				inner.Radius(t.RLg())
				kit.GlassSheen(inner, t.RLg())
				kit.GlassRim(inner)
				for _, shadow := range t.GlassShadow() {
					inner.Shadow(shadow.X, shadow.Y, shadow.Blur, shadow.Spread, shadow.Color)
				}
			} else {
				kit.GlassSheen(inner, 0)
				inner.BorderWidth(0, 1, 0, 1).BorderColor(t.Tone().Hair)
			}
		}
		inner.Children(func() { a.sideContent(c) })
	})
}

func (a *App) sideContent(c *ui.Context) {
	a.sideTop(c)
	ui.Column(c).Grow(1).MinHeight(0).PaddingX(sideContentInset).Clip().Children(func() {
		swap := ui.Column(c).Key("nav-swap").Grow(1).MinHeight(0)
		if progress := kit.SwapProgress(a.navSwapAt, a.frameSoon); progress < 1 {
			swap.Opacity(progress)
		}
		swap.Children(func() {
			a.autoReveal()
			switch a.nav {
			case "search":
				a.searchView(c)
			case "scm":
				a.scmView(c)
			default:
				if a.hasEditorProject() {
					a.filesView(c)
				} else {
					a.openedEditorsSection(c)
				}
			}
		})
	})
}

func sideScrollEdge(c *ui.Context, el ui.Element) ui.Element {
	style := c.Theme()
	trackWidth := style.ScrollbarStyle.Resolve(style).TrackWidth
	return el.MarginEnd(-sideContentInset).PaddingEnd(max(sideContentInset, trackWidth))
}

func sideVScroll(c *ui.Context, key string, state *ui.ScrollState) ui.Element {
	scroll := sideScrollEdge(c, ui.Scroll(c).Key(key))
	if state != nil {
		scroll.TrackScroll(state)
	}
	return kit.ApplyNativeScroll(scroll, key, state, false, true)
}

func navTitle(id string) string {
	for _, nav := range navs {
		if nav.id == id {
			return nav.name
		}
	}
	return "文件"
}

func (a *App) sideTop(c *ui.Context) {
	track := a.tk.Scheme.ID == "c"
	row := ui.Row(c).Gap(4).Padding(2, 8, 6, 8).Shrink(0).AlignItems(ui.Center)
	if track {
		row.Height(theme.HTab).Padding(0, 6, 0, 8)
	}
	row.Children(func() {
		if track {
			ui.Text(c, navTitle(a.nav)).FontWeight(500).PaddingStart(6).Grow(1)
			a.addMenuButton(c)
			return
		}
		items := make([]kit.SegItem, len(navs))
		selected := 0
		count, conflict := a.scmBadge()
		for index, nav := range navs {
			items[index] = kit.SegItem{Icon: nav.icon, Tip: nav.name + " " + a.shortcutLabel(nav.shortcut)}
			if nav.id == "scm" {
				items[index].Tip = scmTip(count, conflict)
				items[index].Dot, items[index].DotKind = count > 0, scmDotKind(conflict)
			}
			if nav.id == a.nav {
				selected = index
			}
		}
		if index := kit.Seg(c, items, selected, kit.SegOpt{Icons: true, Fill: true, Key: "navseg"}); index >= 0 {
			a.switchNav(navs[index].id)
		}
		a.addMenuButton(c)
	})
}

func (a *App) switchNav(id string) {
	if a.nav != id {
		diag.LogUISwitch("nav:"+a.nav, "nav:"+id, 0)
	}
	a.nav, a.sideOpen, a.screen = id, true, ScreenWork
	a.focusSearchOnEnter(id)
}

func itoa(value int) string { return strconv.Itoa(value) }
