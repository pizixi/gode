package app

import (
	"runtime"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/prefs"
	"gode/internal/theme"
)

// 图标偏好键；Dock 的应用入口见 brand.go。
const (
	pAppStyle        = "appearance.appIcon"
	pAppMode         = "appearance.appIconMode"
	pAppTint         = "appearance.appIconTint"
	pFileIcon        = "appearance.fileIcon"
	pTrayStyleLegacy = "appearance.trayStyle"
	// pIconStyleRev 图标偏好版本:2 = 已删掉「织纹」;3 = 合并样式;4 = 移除托盘偏好。
	pIconStyleRev = "appearance.iconStyleRev"
)

// 样式名与顺序以设计稿 brand.js::STYLES 为准(下标 = 偏好值,也是素材文件名里的编号)。
// 默认(下标 0)是提示符;Dock / ⌘Tab 与可选的访达图标共用这一份样式。
var appStyles = []string{"提示符", "经纬", "棋盘", "行", "花括号"}

// migrateIconStyles 迁移图标样式偏好(只做一次,以 pIconStyleRev 为记号):
//   - 版本 < 2(删掉织纹之前):应用图标 旧 织纹 0 / 经纬 1 / 提示符 2 / 棋盘 3 / 行 4 / 花括号 5 → 新 0 / 1 / 0 / 2 / 3 / 4;
//   - 版本 < 4:移除不再使用的托盘偏好。
//
// 从没选过的人(键不存在)本来就跟随默认,现在自然变成提示符。
func migrateIconStyles(p *prefs.Store) {
	rev := 0
	if p != nil {
		rev = p.Int(pIconStyleRev, 0)
	}
	if p == nil || rev >= 4 {
		return
	}
	conv := func(key string, table []int) {
		if !p.Has(key) {
			return
		}
		old := p.Int(key, 0)
		n := 0
		if old >= 0 && old < len(table) {
			n = table[old]
		}
		if n == 0 {
			p.Reset(key)
		} else {
			p.Set(key, n)
		}
		setLog.Info("迁移图标样式偏好", "key", key, "old", old, "new", n)
	}
	if rev < 2 {
		conv(pAppStyle, []int{0, 1, 0, 2, 3, 4})
	}
	p.Reset(pTrayStyleLegacy)
	p.Reset("appearance.trayClick")
	p.Reset("general.tray")
	p.Set(pIconStyleRev, 4)
}

// brandTintPick 「配色」:第一枚「跟随主题」(图标随当前主题变色),其后六枚固定为某一套主题的配色,
// 每枚都是该配色下当前样式的图标小预览(设计稿 brand.js::tintPick)。
func (a *App) brandTintPick(c *ui.Context) {
	t := a.tk
	cur := a.prefs.Int(pAppTint, 0)
	style := a.iconStyleIndex()
	set := func(i int) {
		if i == 0 {
			a.prefs.Reset(pAppTint)
		} else {
			a.prefs.Set(pAppTint, i)
		}
		setLog.Info("选择应用图标配色", "tint", i)
		a.syncBrand()
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		ch := kit.Chip(c, "跟随主题", kit.ChipOpt{On: cur == 0, Line: cur != 0}).Key("ictint-0")
		if cur == 0 {
			ch.Background(t.AcSoft).TextColor(t.AcTx)
		}
		if ch.Clicked() {
			set(0)
		}
		for i, p := range theme.Palettes {
			i, p := i+1, p
			on := cur == i
			b := ui.ButtonBase(c).Key("ictint-"+itoa(i)).Size(40, 40).Radius(t.RMd()).Cursor(ui.CursorPointer).
				Shrink(0).Tooltip(p.Name)
			switch {
			case on:
				b.Background(t.AcSoft).Border(1.5, t.Ac)
			case b.Hovered():
				b.Background(t.Fill1).Border(1, t.Bd2)
			default:
				b.Border(1, t.Bd1)
			}
			b.Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				a.brandAppImg(c, a.appIconNameFor(style, iconPalOf(p.ID), p.Dark), 28)
			})
			if b.Clicked() {
				set(i)
			}
		}
	})
}

func brandSettingsTab() setTabDef {
	if runtime.GOOS == "windows" {
		return setTabDef{id: "brand", title: "应用图标", icon: "grid", desc: "Windows 应用图标预览。", groups: []setGroup{
			{title: "应用图标", rows: []setRow{
				rCustom(windowsAppIconLabel, "可执行文件、安装程序和任务栏使用同一图标。", func(app *App, ctx *ui.Context) {
					app.brandAppImg(ctx, windowsAppIconAsset, 40)
				}),
			}},
		}}
	}
	return setTabDef{id: "brand", title: "应用图标", icon: "grid", desc: "应用图标的样式与外观。", groups: []setGroup{
		{title: "应用图标", body: brandAppBody},
	}}
}

func brandAppBody(a *App, c *ui.Context) {
	ui.Column(c).Padding(10, 12).Gap(6).Children(func() {
		a.brandPreviewDock(c)
	})
	a.settingsRow(c, setRow{key: pAppStyle, def: 0, title: "图标样式", desc: "选择应用图标的样式，立即生效", kind: kNone, right: func(a *App, c *ui.Context) {
		a.brandAppStylePick(c)
	}}, false)
	rows := []setRow{
		rSeg(pAppMode, "图标外观", "浅色 / 深色 / 透明 / 着色;「自动」随当前主题深浅", 0, "自动", "浅色", "深色", "透明", "着色"),
		{key: pAppTint, title: "配色", desc: "默认跟随当前主题变色,也可固定为某一套主题的配色", kind: kNone, right: func(a *App, c *ui.Context) { a.brandTintPick(c) }},
		rTog(pFileIcon, "同时更换访达里的图标", "需要应用所在位置可写;关闭即还原", false),
	}
	for i, r := range rows {
		a.settingsRow(c, r, i == 0)
	}
	a.brandStatusRow(c)
}

// brandStatusRow「当前生效」:显示 Dock / 访达图标套用结果，外加一键「重新应用」。
// 设置本身是即时生效的(改完立刻同步);这一行是兜底与排查入口——哪一处没成功、为什么,一眼可见。
func (a *App) brandStatusRow(c *ui.Context) {
	a.settingsRow(c, setRow{title: "当前生效", desc: "改完设置会立刻套用,不需要重启;若某一处没变,点右边「重新应用」", kind: kNone, right: func(a *App, c *ui.Context) {
		t := a.tk
		ui.Column(c).Gap(4).AlignItems(ui.End).Children(func() {
			line := func(label, val string) {
				col := t.Tx3
				if len(val) >= 2 && val[:2] == "失败" {
					col = t.Err
				}
				ui.Row(c).Gap(6).Children(func() {
					ui.Text(c, label).FontSize(theme.FsCap).TextColor(t.Tx4)
					ui.Text(c, val).FontSize(theme.FsCap).TextColor(col)
				})
			}
			line("Dock", orDash(a.brand.dockState, "待应用"))
			line("访达", orDash(a.brand.finderState, finderOff))
			kit.Btn(c, "重新应用", kit.BtnOpt{Icon: "refresh"}).Key("brand-reapply").OnClick(a.reapplyBrand)
		})
	}}, false)
}

func orDash(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
