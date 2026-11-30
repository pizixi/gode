package app

import (
	"runtime"
	"sync"

	"github.com/egoist/mygo/ui"
	"gode/internal/theme"
)

// 设置页「应用图标」预览使用内嵌素材。

var brandImgCache = struct {
	sync.Mutex
	m map[string]ui.ImageSource
}{m: map[string]ui.ImageSource{}}

// brandImage 解码内嵌素材并缓存。
func brandImage(name string) ui.ImageSource {
	brandImgCache.Lock()
	defer brandImgCache.Unlock()
	if source, ok := brandImgCache.m[name]; ok {
		return source
	}
	data, ok := embeddedIcon(name)
	if !ok {
		brandImgCache.m[name] = nil
		return nil
	}
	src, err := ui.DecodeImage(data)
	if err != nil {
		src = nil
	}
	brandImgCache.m[name] = src
	return src
}

// appIconName 返回应用图标素材名:Windows 固定,macOS 按样式、配色与外观偏好选择。
func (a *App) appIconName(style int) string {
	if runtime.GOOS == "windows" {
		return windowsAppIconAsset
	}
	return a.appIconNameFor(style, a.appIconPal(), a.tk != nil && a.tk.Palette.Dark)
}

// appIconNameFor 指定配色与「自动外观下的深浅」时的素材名(配色色板的小预览用)。
func (a *App) appIconNameFor(style int, pal string, dark bool) string {
	suffix, _ := a.dockIconSuffix(dark)
	if pal != "" {
		if name := appIconAsset(style, pal, suffix); embeddedHas(name) {
			return name
		}
	}
	return appIconAsset(style, "", suffix)
}

// brandAppImg 画一枚应用图标;素材缺失时画占位方块(不会空白)。
func (a *App) brandAppImg(c *ui.Context, name string, px float32) {
	if src := brandImage(name); src != nil {
		ui.Image(c, src).Size(px, px).Fit(ui.Contain)
		return
	}
	ui.Box(c).Size(px, px).Radius(px / 4).Background(a.tk.Fill2)
}

// brandPreviewDock 应用图标组顶部的预览:同一枚图标在 Dock / ⌘Tab / 关于 里的三种尺寸(即时反映偏好)。
func (a *App) brandPreviewDock(c *ui.Context) {
	t := a.tk
	name := a.appIconName(a.iconStyleIndex())
	ui.Row(c).Gap(22).Padding(4, 0).AlignItems(ui.End).Children(func() {
		for _, it := range []struct {
			label string
			px    float32
		}{{"Dock", 56}, {"⌘Tab", 40}, {"关于", 28}} {
			ui.Column(c).Gap(5).AlignItems(ui.Center).Children(func() {
				a.brandAppImg(c, name, it.px)
				ui.Text(c, it.label).FontSize(theme.FsMicro).TextColor(t.Tx4)
			})
		}
	})
}

// brandStyleTile 一张可点的样式卡:上面是图标预览,下面是名称;选中时描边。
func (a *App) brandStyleTile(c *ui.Context, key string, on bool, w, h float32, name string, preview func()) bool {
	t := a.tk
	b := ui.ButtonBase(c).Key(key).Size(w, h).Radius(t.RMd()).Cursor(ui.CursorPointer).Shrink(0)
	hov := b.Hovered()
	switch {
	case on:
		b.Background(t.AcSoft).Border(1.5, t.Ac)
	case hov:
		b.Background(t.Fill1).Border(1, t.Bd2)
	default:
		b.Border(1, t.Bd1)
	}
	b.Children(func() {
		ui.Column(c).Gap(5).AlignItems(ui.Center).Children(func() {
			preview()
			ui.Text(c, name).FontSize(theme.FsCap).FontWeight(map[bool]int{true: 650, false: 500}[on]).
				TextColor(map[bool]ui.Color{true: t.AcTx, false: t.Tx2}[on]).SingleLine()
		})
	})
	return b.Clicked()
}

// brandAppStylePick 图标样式五选一：每张卡预览该样式的应用图标。
func (a *App) brandAppStylePick(c *ui.Context) {
	cur := a.iconStyleIndex()
	ui.Row(c).Gap(6).Wrap().Children(func() {
		for i, name := range appStyles {
			i := i
			if a.brandStyleTile(c, "appsty-"+itoa(i), cur == i, 84, 78, name, func() {
				a.brandAppImg(c, a.appIconName(i), 44)
			}) {
				a.prefs.Set(pAppStyle, i)
				setLog.Info("选择图标样式", "style", name)
				a.syncBrand()
			}
		}
	})
}
