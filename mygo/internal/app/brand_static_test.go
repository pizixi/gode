package app

import (
	"testing"

	"gode/internal/prefs"
)

func TestDockIconDataFallback(t *testing.T) {
	app := New(Options{Palette: "paper", FakeLights: true})
	app.prefs.Set(pAppStyle, 99)
	if len(app.dockIconData(false)) == 0 {
		t.Fatal("越界样式应退回默认图标")
	}
}

func TestEmbeddedAppIconsComplete(t *testing.T) {
	for _, palette := range []string{"", "mist", "celadon", "graphite", "aurora"} {
		for style := range appStyles {
			for _, suffix := range []string{"", "-dark", "-clear", "-tint"} {
				if name := appIconAsset(style, palette, suffix); !embeddedHas(name) {
					t.Errorf("缺少内嵌素材 %s", name)
				}
			}
		}
	}
}

func TestIconStyleDefaultsAndMigration(t *testing.T) {
	if appStyles[0] != "提示符" || len(appStyles) != 5 {
		t.Fatalf("默认应为提示符且共五种: %v", appStyles)
	}
	for oldStyle, newStyle := range []int{0, 1, 0, 2, 3, 4} {
		store := prefs.Memory()
		store.Set(pAppStyle, oldStyle)
		store.Set(pTrayStyleLegacy, 2)
		store.Set("general.tray", true)
		store.Set("appearance.trayClick", 1)
		for range 2 {
			migrateIconStyles(store)
			if got := store.Int(pAppStyle, 0); got != newStyle || store.Has(pTrayStyleLegacy) || store.Has("general.tray") || store.Has("appearance.trayClick") {
				t.Errorf("旧样式 %d 应迁移成 %d 并去除托盘偏好，得到 %d", oldStyle, newStyle, got)
			}
		}
	}
}
