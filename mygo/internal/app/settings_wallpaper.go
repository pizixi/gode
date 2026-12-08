package app

import (
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"gode/internal/demo"
	"gode/internal/kit"
	"gode/internal/theme"
)

func windowAppearanceGroup() setGroup {
	return setGroup{title: "壁纸与窗口", rows: []setRow{
		rCustom("窗口壁纸", "图片居中铺满窗口。支持 PNG、JPEG、WebP、GIF、BMP、TIFF。大图自动缩放，不修改原文件。", (*App).wallpaperControls),
		rCustom("壁纸模糊", "只模糊图片，不模糊代码与界面文字。", (*App).wallpaperBlurSlider),
		rCustom("窗口不透明度", "低于 100% 时可看见窗口后方，包括文字在内的整个窗口一起变透明。", (*App).windowOpacitySlider),
		rCustom("系统背景模糊", "使用系统原生磨砂。Windows 仅支持 Windows 11 22H2 或更新版本。", (*App).windowFrostToggle),
		rCustom("恢复默认", "清除壁纸，关闭模糊，将窗口恢复为完全不透明。", (*App).resetWindowAppearanceButton),
	}, body: (*App).windowAppearanceStatus}
}

func (a *App) wallpaperControls(c *ui.Context) {
	readOnly := !a.persistPrefs() || a.look.picking
	ui.Row(c).Gap(4).Shrink(0).Children(func() {
		kit.Btn(c, "选择图片…", kit.BtnOpt{Small: true}).Disabled(readOnly || a.win == nil).OnClick(a.chooseWallpaper)
		kit.Btn(c, "示例", kit.BtnOpt{Small: true}).Disabled(readOnly).OnClick(func() { a.setWallpaper(demo.WallpaperSample) })
		kit.Btn(c, "清除", kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).Disabled(readOnly || a.look.wallpaper.path == "").OnClick(func() { a.setWallpaper("") })
	})
}

func (a *App) wallpaperBlurSlider(c *ui.Context) {
	wallpaper := &a.look.wallpaper
	a.appearanceSlider(c, kWallpaperBlur, "壁纸模糊", " px", wallpaper.wantedBlur, 0, 24, 2, 0, !a.wallpaperVisible())
}

func (a *App) windowOpacitySlider(c *ui.Context) {
	disabled := a.look.reduce || a.look.windowsFrost || a.frostNeedsReopen()
	a.appearanceSlider(c, kWindowOpacity, "窗口不透明度", "%", a.opacityPref(), 60, 100, 5, 100, disabled)
}

func (a *App) appearanceSlider(c *ui.Context, key, label, unit string, current, minimum, maximum, step, defaultValue int, disabled bool) {
	ui.Row(c).Gap(6).Shrink(0).AlignItems(ui.Center).Children(func() {
		value := float64(current)
		ui.StepSlider(c.Key(key), &value, float64(minimum), float64(maximum), float64(step)).
			Label(label).Width(theme.Px(106)).Shrink(0).Disabled(disabled || !a.persistPrefs()).OnChange(func() {
			var saved any
			if int(value) != defaultValue {
				saved = int(value)
			}
			appearanceLog.Debug("调整窗口外观", "key", key, "value", int(value))
			a.changeWindowAppearance(map[string]any{key: saved})
		})
		ui.Text(c, itoa(current)+unit).MinWidth(theme.Px(41)).TextAlign(ui.End).FontFeatures("tnum").TextColor(a.tk.Tx2)
	})
}

func (a *App) windowFrostToggle(c *ui.Context) {
	on := a.prefs.Bool(kWindowFrost, false)
	ui.Switch(c.Key(kWindowFrost), &on).Label("系统背景模糊").Shrink(0).
		Disabled(!a.persistPrefs() || a.look.reduce || !systemFrostSupported()).OnChange(func() {
		var saved any
		if on {
			saved = true
		}
		appearanceLog.Info("切换系统背景模糊", "enabled", on)
		a.changeWindowAppearance(map[string]any{kWindowFrost: saved})
	})
}

func (a *App) resetWindowAppearanceButton(c *ui.Context) {
	modified := a.look.wallpaper.path != "" || a.look.wallpaper.wantedBlur != 0 || a.opacityPref() != 100 || a.prefs.Bool(kWindowFrost, false)
	kit.Btn(c, "恢复默认", kit.BtnOpt{Small: true, Icon: "undo"}).Disabled(!a.persistPrefs() || !modified || a.look.picking).OnClick(func() {
		appearanceLog.Info("恢复壁纸与窗口默认设置")
		a.look.pickerError = ""
		a.changeWindowAppearance(map[string]any{kWallpaperPath: nil, kWallpaperBlur: nil, kWindowOpacity: nil, kWindowFrost: nil})
	})
}

func (a *App) windowAppearanceStatus(c *ui.Context) {
	tokens := a.tk
	wallpaper := &a.look.wallpaper
	ui.Column(c).Padding(7, 12).Gap(3).BorderWidth(1, 0, 0, 0).BorderColor(tokens.Bd1).Children(func() {
		status := func(text string, color ui.Color) {
			ui.Text(c, text).FontSize(theme.FsCap).TextColor(color).LineHeight(theme.LhUI)
		}
		if wallpaper.path == "" {
			status("未选择壁纸，使用窗口背景。", tokens.Tx3)
		} else {
			name := filepath.Base(wallpaper.path)
			if wallpaper.path == demo.WallpaperSample {
				name = "示例壁纸"
			}
			ui.Text(c, name).SingleLine().Tooltip(wallpaper.path).FontSize(theme.FsCap).TextColor(tokens.Tx3)
			switch {
			case wallpaper.message != "":
				status(wallpaper.message, tokens.Err)
			case wallpaper.bitmap == nil:
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					kit.SpinRing(c, tokens.Ac)
					status("正在加载壁纸…", tokens.Tx3)
				})
			case a.look.contrast:
				status("系统使用高对比度，已暂时隐藏壁纸。", tokens.Warn)
			}
		}
		if a.look.pickerError != "" {
			status(a.look.pickerError, tokens.Err)
		}
		switch {
		case a.look.reduce:
			status("系统要求降低透明度，已暂停窗口透明和系统磨砂。", tokens.Warn)
		case !systemFrostSupported():
			status("此系统不支持原生磨砂；仍可使用壁纸模糊和整窗半透明。", tokens.Tx3)
		case a.frostNeedsReopen():
			status("Windows 的磨砂和整窗半透明不能同时使用。退出应用后重新打开，即可切换。", tokens.Warn)
		case a.wantedVibrancy() != "" && a.win != nil && !a.look.materialVisible:
			status("系统当前未提供磨砂，已使用窗口背景。", tokens.Warn)
		case a.look.materialVisible && a.wallpaperVisible():
			status("当前壁纸覆盖系统背景，清除壁纸后可看到磨砂。", tokens.Tx3)
		case a.look.windowsFrost:
			status("磨砂窗口固定为 100% 不透明度；关闭磨砂并重新打开后可调整。", tokens.Tx3)
		}
		if !a.persistPrefs() {
			status("请在主窗口修改外观偏好。", tokens.Tx3)
		}
		if a.look.saving || a.look.demoState == "save-loading" {
			status("正在保存外观…", tokens.Tx3)
		} else if a.look.saveError || a.look.demoState == "save-error" {
			status("外观未保存。请检查设置目录权限后重试。", tokens.Err)
			kit.Btn(c, "重试保存", kit.BtnOpt{Small: true}).AlignSelf(ui.Start).OnClick(a.saveWindowAppearance)
		}
		status("改动自动保存。大图缩略纹理仅在本机缓存；设置备份不包含路径或图片。", tokens.Tx3)
	})
}
