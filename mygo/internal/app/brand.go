package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"gode/internal/diag"
)

var brandLog = diag.L("brand")

type brand struct {
	dockSig, dockState     string
	finderSig, finderState string
}

func (a *App) initBrand() {
	if runtime.GOOS == "windows" {
		a.setWindowsTaskbarIcon()
		return
	}
	a.syncBrand()
}

func (a *App) syncBrand() {
	if runtime.GOOS == "windows" || a.secondary || testing.Testing() || !mygo.App.IsReady() {
		return
	}
	defer diag.SpanSlow("brand", "同步图标", 50*time.Millisecond)()
	dark := a.tk.Dark()
	if signature := a.dockSignature(dark); signature != a.brand.dockSig {
		a.brand.dockSig = signature
		a.setDockIconFromPrefs(dark)
	}
	a.syncFinderIcon(dark)
}

func (a *App) iconStyleIndex() int {
	return clampInt(a.prefs.Int(pAppStyle, 0), 0, len(appStyles)-1)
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
