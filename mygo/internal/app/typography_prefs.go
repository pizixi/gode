package app

import (
	"gode/internal/theme"
)

const (
	pFontPreset = "appearance.fontPreset"
	fontCustom  = 4
)

var fontPresetPairs = []struct{ ui, font int }{
	{90, 95},                    // 紧凑
	{theme.DefaultUIScale, 100}, // 标准 = 两个滑块的默认值,全新安装即在此档
	{110, 105},                  // 舒适
	{125, 115},                  // 大字
}

func (a *App) fontPresetForChange(key string, value int) any {
	scale := a.prefs.Int(pUIScale, theme.DefaultUIScale)
	font := a.prefs.Int(pFontScale, 100)
	if key == pUIScale {
		scale = value
	} else {
		font = value
	}
	for index, pair := range fontPresetPairs {
		if scale == pair.ui && font == pair.font {
			if index == 1 {
				return nil
			}
			return index
		}
	}
	return fontCustom
}

// applyFontPresetChoice 应用字号预设(0–3)。
func (a *App) applyFontPresetChoice(index int) {
	if !a.persistPrefs() || index < 0 || index >= len(fontPresetPairs) {
		return
	}
	pair := fontPresetPairs[index]
	patch := map[string]any{pUIScale: nil, pFontScale: nil, pFontPreset: nil}
	if index != 1 {
		patch[pUIScale], patch[pFontScale], patch[pFontPreset] = pair.ui, pair.font, index
	}
	a.updateSettingPrefs(patch, "偏好", pFontPreset)
	theme.SetUIScale(pair.ui)
}
