package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

// T 是当前令牌的简写。
func (a *App) t() *theme.Tokens { return a.tk }

func (a *App) glassIsland(el ui.Element, clarity float32, tint ui.Color) {
	t := a.tk
	if !t.Glass() {
		return
	}
	if a.customWindowBackground() {
		el.Background(t.BG.Alpha(.28)).Clip()
		if t.Scheme.ID == "b" {
			el.Radius(t.RLg())
		}
		return
	}
	el.Material(kit.GlassPane(clarity, tint)).Clip()
	if t.Scheme.ID != "b" {
		kit.GlassSheen(el, 0)
		el.BorderWidth(0, 1, 0, 1).BorderColor(t.Tone().Hair)
		return
	}
	el.Radius(t.RLg())
	kit.GlassSheen(el, t.RLg())
	kit.GlassRim(el)
	for _, shade := range t.GlassShadow() {
		el.Shadow(shade.X, shade.Y, shade.Blur, shade.Spread, shade.Color)
	}
}

// root 是窗口根:标题栏 + 主体(图标轨 / 导航栏 / 舞台)+ 状态栏。
func (a *App) root(c *ui.Context) {
	t := a.tk
	root := ui.Column(c).Fill().FontSize(theme.FsBody).TextColor(t.Tx1)
	root.Background(t.Chrome)
	if a.look.materialVisible && !a.wallpaperVisible() {
		c.Root().Background(ui.Transparent)
		root.Background(t.Chrome.Alpha(.76))
	} else if k := a.bgGlow(); k > 0 && !a.wallpaperVisible() {
		root.RadialGradient(ui.RadialGradient{
			Center: ui.Point{X: 0, Y: 0}, Radius: 1500,
			Stops: []ui.GradientStop{{Color: t.Chrome.Mix(t.Ac, k), At: 0}, {Color: t.Chrome, At: .55}},
		})
	}
	// 「你在哪」(⌘W 关标签还是关窗口,见 close_ctx.go):根上先记成「其它」,工作区 / 底部面板再各自覆盖
	root.ObserveInput(a.zoneObserve(zoneOther))
	a.zoneBegin()
	defer func() { a.zoneSync(root.FocusWithin()) }()
	root.Children(func() {
		if a.wallpaperVisible() {
			ui.Image(c.Key("window-wallpaper"), a.look.wallpaper.bitmap).Fit(ui.Cover).
				Absolute().Top(0).Right(0).Bottom(0).Left(0).Opacity(.34).PassThrough()
		}
		a.guard(c, "标题栏", "titlebar", guardChip, func() { a.titlebar(c) })
		a.termFocus, a.termFocusWithin = nil, nil
		if a.screen == ScreenSettings {
			a.guard(c, "设置", "settings", guardCard, func() { a.settingsPage(c) }) // 设置是整窗页面:没有导航栏与舞台
		} else {
			a.body(c)
		}
		a.guard(c, "状态栏", "statusbar", guardChip, func() { a.statusbar(c) })
		a.guard(c, "命令面板", "palette", guardSilent, func() { a.paletteView(c) })
		a.guard(c, "快速选择", "quick", guardSilent, func() { a.quickView(c) })
		a.guard(c, "项目对话框", "projdlg", guardSilent, func() { a.projDialogs(c) })
		a.guard(c, "动效总览", "motion", guardSilent, func() { a.motionCatalogOverlay(c) })
		a.guard(c, "浮层", "overlay", guardSilent, func() { a.overlayLayer(c) })
		a.guard(c, "图表查看器", "mermaid", guardSilent, func() { a.mermaidViewerOverlay(c) })
		a.guard(c, "图片灯箱", "lightbox", guardSilent, func() { a.lightboxOverlay(c) })
		if a.toast != "" { // 一句话轻提示统一走通知样式
			a.flash(a.toast)
			a.toast = ""
		}
		a.guard(c, "通知", "toasts", guardSilent, func() { a.noticeToasts(c) })
		if a.delUndo.Active() {
			ui.Row(c).Justify(ui.Center).Padding(0, 0, 8, 0).Children(func() {
				kit.UndoBar(c, &a.delUndo)
			})
		}
	})
}

// body 是标题栏与状态栏之间的主体。
func (a *App) body(c *ui.Context) {
	t := a.tk
	gap := t.Scheme.GapPane
	ui.Row(c).Grow(1).MinHeight(0).PaddingX(gap).AlignItems(ui.Stretch).Children(func() {
		if t.Scheme.ID == "c" && a.zenLayout == nil {
			a.rail(c)
		}
		a.guard(c, "导航栏", "side", guardCard, func() { a.side(c) })
		a.editorPane(c)
	})
}

// pane 是舞台里的一块面板:底色 BG;方案 A / C 左侧一条细线,方案 B 是带阴影的圆角岛。
func (a *App) pane(c *ui.Context, opaque bool) ui.Element {
	t := a.tk
	p := ui.Column(c).MinWidth(0).Clip()
	if opaque {
		p.Background(t.BG)
	} else if a.customWindowBackground() {
		p.Background(t.BG.Alpha(.28))
	} else if t.Glass() {
		p.Material(kit.GlassPane(kit.ClarityContent, t.Tone().ChatTint)) // 流光:玻璃面板,取 macOS 的标准材质(对话 / 整页)+ 一点暖色,不是纯白;导航与工作区另用 ClaritySidebar
		if t.Scheme.ID == "b" {                                          // 顶部渐隐的白色高光(玻璃的「厚度」),按岛的圆角裁剪
			kit.GlassSheen(p, t.RLg())
		} else {
			kit.GlassSheen(p, 0)
		}
	} else {
		p.Background(t.BG)
	}
	switch t.Scheme.ID {
	case "b":
		p.Radius(t.RLg())
		kit.GlassRim(p) // 渐变高光边只给方案 B 的浮岛:A / C 面板相接,只要一条左侧细线(此前不分方案都加,A / C 的交界上多出一条深色竖线)
		shadow := t.Shadow1()
		if t.Glass() {
			shadow = t.GlassShadow()
		}
		for _, s := range shadow {
			p.Shadow(s.X, s.Y, s.Blur, s.Spread, s.Color)
		}
	default:
		if t.Glass() {
			// 流光 A / C:两侧各一条不透明细线,盖住玻璃着色器在面板边缘留下的 1px 深色暗边(相接处会是两条细线)
			p.BorderWidth(0, 1, 0, 1).BorderColor(t.Tone().Hair)
		} else {
			p.BorderWidth(0, 0, 0, 1).BorderColor(t.Bd2)
		}
	}
	return p
}
