package app

import (
	"sync"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func desktopIsDark() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	light, _, err := key.GetIntegerValue("AppsUseLightTheme")
	return err == nil && light == 0
}

// InitNativeAppearance 在创建窗口前设置原生外观,随后响应系统深浅变化。
func (a *App) InitNativeAppearance() {
	a.syncNativeAppearance()
	mygo.Theme.OnUpdated(func() {
		if !a.prefs.Bool(pSysFollow, false) {
			return
		}
		palette := a.preferredPalette()
		if a.paletteOn && a.pq.sub == "theme" {
			a.pq.origPal = palette.ID
			return
		}
		if a.pal.ID != palette.ID {
			a.pal = palette
			a.accent = a.accentPref()
			a.retheme()
			a.redraw()
		}
	})
}

var legacyDarkCaption = sync.OnceValue(func() bool {
	version := windows.RtlGetVersion()
	return version.MajorVersion == 10 && version.BuildNumber < 18985
})

var systemFrostSupported = sync.OnceValue(func() bool {
	return windows.RtlGetVersion().BuildNumber >= 22621
})

func (a *App) syncNativeAppearance() {
	source := mygo.ThemeLight
	var dark int32
	if a.tk.Palette.Dark {
		source, dark = mygo.ThemeDark, 1
	}
	if a.win != nil && legacyDarkCaption() {
		const immersiveDarkModeLegacy = 19
		if hwnd := a.win.NativeHandle(); hwnd != 0 {
			if err := windows.DwmSetWindowAttribute(windows.HWND(hwnd), immersiveDarkModeLegacy, unsafe.Pointer(&dark), uint32(unsafe.Sizeof(dark))); err != nil {
				log.Debug("旧版 Windows 标题栏外观未应用", "err", err)
			}
		}
	}
	if mygo.Theme.Source() != source {
		mygo.Theme.SetSource(source)
	}
}
