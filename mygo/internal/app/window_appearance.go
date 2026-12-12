package app

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"gode/internal/demo"
	"gode/internal/diag"
)

const (
	kWallpaperPath = "appearance.wallpaper"
	kWallpaperBlur = "appearance.wallpaperBlur"
	kWindowOpacity = "appearance.windowOpacity"
	kWindowFrost   = "appearance.windowFrost"
)

var appearanceLog = diag.L("appearance")

type wallpaperState struct {
	path, message            string
	wantedBlur, renderedBlur int
	generation               uint64
	working, simulated       bool
	reload                   bool
	original                 *image.RGBA
	bitmap                   *ui.Bitmap
}

type windowAppearance struct {
	wallpaper                      wallpaperState
	picking                        bool
	pickerError                    string
	saving, savePending, saveError bool
	windowsFrost, materialVisible  bool
	nativeFrost                    mygo.Vibrancy
	nativeOpacity                  int
	reduce, contrast               bool
	demoState                      string
}

func (a *App) opacityPref() int { return min(max(a.prefs.Int(kWindowOpacity, 100), 60), 100) }

// ConfigureWindowAppearance 让 Windows 在创建窗口时选定 DirectComposition 或整窗透明。
func (a *App) ConfigureWindowAppearance(opts *mygo.WindowOptions) {
	a.look.windowsFrost = runtime.GOOS == "windows" && systemFrostSupported() && a.prefs.Bool(kWindowFrost, false)
	if a.look.windowsFrost {
		opts.Vibrancy = mygo.VibrancyAcrylic
	}
	a.look.nativeFrost, a.look.nativeOpacity = opts.Vibrancy, 100
}

func (a *App) frostNeedsReopen() bool {
	return runtime.GOOS == "windows" && systemFrostSupported() && a.prefs.Bool(kWindowFrost, false) != a.look.windowsFrost
}

func (a *App) wantedVibrancy() mygo.Vibrancy {
	if a.look.reduce || !a.prefs.Bool(kWindowFrost, false) {
		return mygo.VibrancyNone
	}
	if a.look.windowsFrost {
		return mygo.VibrancyAcrylic
	}
	if runtime.GOOS == "darwin" {
		return mygo.VibrancyHUD
	}
	return mygo.VibrancyNone
}

func (a *App) syncWindowAppearance(c *ui.Context) {
	system := c.Preferences()
	look := &a.look
	look.contrast = system.HighContrast
	look.reduce = system.ReduceTransparency || system.HighContrast || look.demoState == "reduced"
	a.tk.ReduceTransp = look.reduce
	frost := a.wantedVibrancy()
	look.materialVisible = c.Vibrancy() && frost != mygo.VibrancyNone
	opacity := a.opacityPref()
	if look.reduce || look.windowsFrost {
		opacity = 100
	}
	if a.win == nil || (frost == look.nativeFrost && opacity == look.nativeOpacity) {
		return
	}
	setFrost, setOpacity := frost != look.nativeFrost, opacity != look.nativeOpacity
	look.nativeFrost, look.nativeOpacity = frost, opacity
	win := a.win
	win.Update(func() {
		if setFrost {
			win.SetVibrancy(frost)
		}
		if setOpacity {
			win.SetOpacity(float64(opacity) / 100)
		}
	})
}

func (a *App) wallpaperVisible() bool { return a.look.wallpaper.bitmap != nil && !a.look.contrast }

func (a *App) customWindowBackground() bool { return a.wallpaperVisible() || a.look.materialVisible }

func (a *App) overWindowBackground(color ui.Color, alpha float32) ui.Color {
	if a.customWindowBackground() {
		return color.Alpha(alpha)
	}
	return color
}

func (a *App) chooseWallpaper() {
	if a.win == nil || !a.persistPrefs() || a.look.picking {
		return
	}
	a.look.picking = true
	a.look.pickerError = ""
	win := a.win
	appearanceLog.Info("打开壁纸选择器")
	a.bg("选择壁纸", func() func() {
		defer diag.SpanSlow("appearance", "等待壁纸选择", time.Minute)()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win, Title: "选择窗口壁纸", ButtonLabel: "设为壁纸",
			Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "webp", "gif", "bmp", "tif", "tiff"}}},
		})
		return func() {
			a.look.picking = false
			if err != nil {
				appearanceLog.Warn("壁纸选择器失败", "err", err)
				a.look.pickerError = "无法打开文件选择器。请重试。"
			} else if len(paths) > 0 {
				a.setWallpaper(paths[0])
			}
		}
	})
}

func (a *App) setWallpaper(path string) {
	if !a.persistPrefs() {
		return
	}
	a.look.pickerError = ""
	var value any
	if path != "" {
		value = path
		appearanceLog.Info("更换壁纸", "name", filepath.Base(path))
	} else {
		appearanceLog.Info("清除壁纸")
	}
	if a.prefs.Update(map[string]any{kWallpaperPath: value}) {
		a.saveWindowAppearance()
	}
	a.syncWallpaper(true)
}

func (a *App) syncWallpaper(reload bool) {
	wallpaper := &a.look.wallpaper
	path := a.prefs.Str(kWallpaperPath, "")
	if path != wallpaper.path || reload {
		*wallpaper = wallpaperState{path: path, generation: wallpaper.generation + 1, working: wallpaper.working, reload: reload || path == ""}
	}
	wallpaper.wantedBlur = min(max(a.prefs.Int(kWallpaperBlur, 0), 0), 24)
	a.loadWallpaperTexture()
}

func (a *App) loadWallpaperTexture() {
	wallpaper := &a.look.wallpaper
	if wallpaper.working || wallpaper.simulated || wallpaper.message != "" || (wallpaper.path == "" && !wallpaper.reload) {
		return
	}
	if wallpaper.bitmap != nil && wallpaper.renderedBlur == wallpaper.wantedBlur {
		return
	}
	wallpaper.working = true
	path, blur, generation := wallpaper.path, wallpaper.wantedBlur, wallpaper.generation
	original := wallpaper.original
	var cache wallpaperCache
	if !a.runDemo {
		cache = wallpaperCache{name: filepath.Join(diag.Home(), "cache", "wallpaper-v1.rgba"), write: a.persistPrefs(), reload: wallpaper.reload}
	}
	a.bg("处理壁纸", func() func() {
		defer diag.SpanSlow("appearance", "处理壁纸纹理", 100*time.Millisecond)()
		var err error
		var bitmap *ui.Bitmap
		if !diag.Guard("处理壁纸纹理", func() {
			if path == "" {
				cache.discard()
				return
			}
			if original == nil {
				original, err = loadWallpaper(path, cache)
			}
			if err == nil {
				bitmap = ui.NewBitmap(blurWallpaper(original, blur))
			}
		}) {
			err = errors.New("壁纸解码或缩放失败")
		}
		if err != nil {
			appearanceLog.Warn("壁纸加载失败", "err", err)
		}
		return func() {
			wallpaper.working = false
			if generation == wallpaper.generation {
				wallpaper.reload = false
				wallpaper.original = original
				if err != nil {
					wallpaper.message = wallpaperError(err)
				} else if blur == wallpaper.wantedBlur {
					wallpaper.bitmap, wallpaper.renderedBlur = bitmap, blur
				}
			}
			a.loadWallpaperTexture()
		}
	})
}

func wallpaperError(err error) string {
	switch {
	case errors.Is(err, errWallpaperFileSize):
		return errWallpaperFileSize.Error() + "。请压缩图片后重新选择。"
	case errors.Is(err, errWallpaperDimensions):
		return errWallpaperDimensions.Error() + "。请缩小图片后重新选择。"
	case errors.Is(err, os.ErrNotExist):
		return "找不到原图片。请重新选择或清除。"
	case errors.Is(err, os.ErrPermission):
		return "没有权限读取图片。请重新选择或清除。"
	default:
		return "无法加载壁纸。请重新选择或清除。"
	}
}

func (a *App) changeWindowAppearance(patch map[string]any) {
	if a.persistPrefs() && a.prefs.Update(patch) {
		if a.settingSave.afterSave != nil {
			a.settingSave.revision++
		}
		a.syncWallpaper(false)
		a.saveWindowAppearance()
	}
}

func (a *App) saveWindowAppearance() {
	look := &a.look
	if look.demoState == "save-error" || look.demoState == "save-loading" {
		look.demoState = ""
	}
	if look.saving {
		look.savePending = true
		return
	}
	look.saving, look.savePending = true, false
	store := a.prefs
	a.bg("保存窗口外观", func() func() {
		err := store.Save()
		return func() {
			look.saving, look.saveError = false, err != nil
			if look.savePending {
				a.saveWindowAppearance()
			}
		}
	})
}

// SavePendingWindowAppearance 在界面循环退出后写回尚未完成的最后一次改动。
func (a *App) SavePendingWindowAppearance() {
	if a.persistPrefs() && (a.look.saving || a.look.savePending || a.look.saveError) {
		_ = a.prefs.Save()
	}
}

func (a *App) demoWallpaper(state string) {
	if !a.runDemo {
		return
	}
	a.openSettings("appearance")
	a.look.demoState = ""
	path, loading := demo.WallpaperScenario(state)
	var err error
	switch state {
	case "error":
		err = os.ErrNotExist
	case "file-limit":
		err = errWallpaperFileSize
	case "pixel-limit":
		err = errWallpaperDimensions
	}
	if loading || err != nil {
		message := ""
		if err != nil {
			message = wallpaperError(err)
		}
		a.prefs.Update(map[string]any{kWallpaperPath: path, kWallpaperBlur: nil})
		wallpaper := &a.look.wallpaper
		*wallpaper = wallpaperState{path: path, message: message, simulated: true, generation: wallpaper.generation + 1, working: wallpaper.working}
		return
	}
	if state == "work" {
		a.screen = ScreenWork
	}
	a.setWallpaper(path)
	a.look.demoState = state
}
