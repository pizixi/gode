package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"gode/internal/diag"
	"gode/internal/product"
)

var brandLog = diag.L("brand")

type brand struct {
	tray                   *mygo.Tray
	trayClickOff           func()
	trayIcon               string
	dockSig, dockState     string
	finderSig, finderState string
}

func (a *App) initBrand() {
	if runtime.GOOS == "windows" {
		a.setWindowsTaskbarIcon()
	}
	a.syncBrand()
}

func (a *App) syncBrand() {
	if a.secondary || testing.Testing() || !mygo.App.IsReady() {
		return
	}
	defer diag.SpanSlow("brand", "同步图标", 50*time.Millisecond)()
	if runtime.GOOS != "windows" {
		dark := a.tk.Dark()
		if signature := a.dockSignature(dark); signature != a.brand.dockSig {
			a.brand.dockSig = signature
			a.setDockIconFromPrefs(dark)
		}
		a.syncFinderIcon(dark)
	}
	a.syncTray()
}

func (a *App) iconStyleIndex() int {
	return clampInt(a.prefs.Int(pAppStyle, 0), 0, len(appStyles)-1)
}

func trayFileName(style int) string {
	if style == 0 {
		return "tray-idle.png"
	}
	return "tray-s" + itoa(style) + "-idle.png"
}

func (a *App) trayMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示 " + product.Name, Click: func(*mygo.MenuItem, *mygo.Window) { a.showMainWindow("托盘") }},
		{Label: "设置…", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.openSettings("appearance")
			a.showMainWindow("托盘设置")
			a.redraw()
		}},
		{Label: "退出 " + product.Name, Role: mygo.RoleQuit},
	})
}

func (a *App) syncTray() {
	state := &a.brand
	if !a.prefs.Bool("general.tray", true) {
		if state.tray != nil {
			state.tray.Destroy()
			state.tray, state.trayClickOff, state.trayIcon = nil, nil, ""
		}
		return
	}
	name, template := trayFileName(a.iconStyleIndex()), true
	data, ok := embeddedIcon(name)
	if runtime.GOOS == "windows" {
		var err error
		name, template = windowsAppIconAsset, false
		data, err = windowsIconData()
		ok = err == nil
	}
	if !ok {
		brandLog.Warn("无法加载托盘图标", "name", name)
		return
	}
	if state.tray == nil {
		tray, err := mygo.NewTray(mygo.TrayOptions{ID: product.Name + ".main", Icon: data, IconIsTemplate: template, ToolTip: product.Name})
		if err != nil {
			brandLog.Warn("创建托盘失败", "err", err)
			return
		}
		state.tray, state.trayIcon = tray, name
		tray.OnRightClick(func() {
			if state.tray == tray && a.prefs.Int(pTrayClick, 0) != 0 {
				tray.SetMenu(a.trayMenu())
				tray.PopUpMenu()
				tray.SetMenu(nil)
			}
		})
	} else if name != state.trayIcon {
		if err := state.tray.SetIcon(data, template); err != nil {
			brandLog.Warn("应用托盘图标失败", "err", err)
		} else {
			state.trayIcon = name
		}
	}
	if state.trayClickOff != nil {
		state.trayClickOff()
		state.trayClickOff = nil
	}
	if a.prefs.Int(pTrayClick, 0) == 0 {
		state.tray.SetMenu(a.trayMenu())
	} else {
		state.tray.SetMenu(nil)
		state.trayClickOff = state.tray.OnClick(func() { a.showMainWindow("托盘") })
	}
}

func iconAssetPath(name string) string {
	candidates := []string{filepath.Join("assets", "icon", name), filepath.Join("..", "assets", "icon", name)}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(dir, "..", "Resources", name), filepath.Join(dir, "..", "..", "..", "assets", "icon", name))
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
