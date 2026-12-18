package app

import (
	"testing"

	"gode/internal/theme"
)

func TestSettingsContentWidth(t *testing.T) {
	a := New(Options{})
	a.winW = 1200
	if w := a.settingsContentWidth(); w != 760 {
		t.Fatalf("默认设置列宽 760,得 %v", w)
	}
	a.prefs.Set(pSetWidth, 0)
	if w := a.settingsContentWidth(); w != 620 {
		t.Fatalf("窄档 620,得 %v", w)
	}
	a.winW = 800
	if w := a.settingsContentWidth(); w != 0 {
		t.Fatalf("窄窗应 0(铺满),得 %v", w)
	}
}

func TestFontPresetApply(t *testing.T) {
	a := New(Options{})
	a.applyFontPresetChoice(0)
	if a.prefs.Int(pUIScale, theme.DefaultUIScale) != 90 || a.prefs.Int(pFontScale, 100) != 95 {
		t.Fatalf("紧凑预设应 90/95")
	}
	a.applyFontPresetChoice(2)
	if a.prefs.Int(pUIScale, theme.DefaultUIScale) != 110 || a.prefs.Int(pFontScale, 100) != 105 {
		t.Fatalf("舒适预设应 110/105")
	}
	if theme.UIScale() < 1.09 {
		t.Fatalf("uiScale 应随预设更新,得 %v", theme.UIScale())
	}
}

func TestFontPresetManualChanges(test *testing.T) {
	app := New(Options{})
	row := setRow{key: pFontScale, kind: kStep, def: 100}
	app.setPref(row, 105)
	if app.prefs.Int(pFontPreset, 1) != fontCustom || app.settingSave.revision != 1 {
		test.Fatal("从标准档修改字号应在一次更新中切换为自定义")
	}
	app.resetPref(row)
	if app.prefs.Has(pFontPreset) || app.prefs.Has(pFontScale) || app.settingSave.revision != 2 {
		test.Fatal("还原到标准组合应一起移除字号与预设覆盖")
	}
}

func TestMarkdownPreviewFontScale(t *testing.T) {
	a := New(Options{})
	for _, scale := range []int{85, 100, 150} {
		a.prefs.Set(pFontScale, scale)
		size := theme.FsRead * (float32(scale) / 100)
		preview, cell := a.mdOptions().Theme, a.mdCellOptions().Theme
		if preview.FontSize != size || cell.FontSize != size || a.rtFont().Size != size {
			t.Fatalf("预览缩放 %d%% 时，正文、列表与表格应同时更新到 %g", scale, size)
		}
		if preview.CodeSize != 1 || preview.InlineCodeSize != 1 || cell.InlineCodeSize != 1 || a.rtTheme().CodeSize != 1 {
			t.Fatalf("预览缩放 %d%% 时，代码应使用正文字号", scale)
		}
	}
}

// 预设行点「还原」要把界面大小与正文字号一起还原(此前只还原了预设键本身,界面仍停在放大状态)。
func TestFontPresetResetRestoresScales(t *testing.T) {
	a := New(Options{})
	a.applyFontPresetChoice(2) // 舒适 110/105
	row := setRow{key: pFontPreset, def: 1}
	a.resetPref(row)
	if got := a.prefs.Int(pUIScale, theme.DefaultUIScale); got != theme.DefaultUIScale {
		t.Fatalf("界面大小应还原为 %d,得 %d", theme.DefaultUIScale, got)
	}
	if got := a.prefs.Int(pFontScale, 100); got != 100 {
		t.Fatalf("正文字号应还原为 100,得 %d", got)
	}
	if a.prefs.Has(pFontPreset) {
		t.Fatal("预设键应回到默认(不落盘)")
	}
	if theme.UIScale() != float32(theme.DefaultUIScale)/100 {
		t.Fatalf("界面缩放应回到默认,得 %v", theme.UIScale())
	}
}
