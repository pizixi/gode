package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
	"gode/internal/app"
	"gode/internal/diag"
	"gode/internal/prefs"
	"gode/internal/product"
	"gode/internal/projects"
	"gode/internal/workspace"
)

var log = diag.L("app")
var version = "0.2.10-mygo"

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if value, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return value
	}
	return fallback
}

func resolveDemo(dev bool) bool {
	memo := filepath.Join(diag.Home(), "dev-mode")
	explicit := ""
	switch env("GODE_DEMO", os.Getenv("MINI_DEMO")) {
	case "1":
		explicit = "demo"
	case "0":
		explicit = "real"
	}
	for _, arg := range os.Args[1:] {
		switch arg {
		case "--demo":
			explicit = "demo"
		case "--real":
			explicit = "real"
		}
	}
	if explicit != "" {
		if dev && os.MkdirAll(filepath.Dir(memo), 0o700) == nil {
			_ = os.WriteFile(memo, []byte(explicit), 0o600)
		}
		return explicit == "demo"
	}
	if dev {
		data, err := os.ReadFile(memo)
		return err == nil && strings.TrimSpace(string(data)) == "demo"
	}
	return false
}

func main() {
	dev := os.Getenv("GODE_DEV") != ""
	secondary, project, virt, paths := app.ParseArgs()
	demoMode := resolveDemo(dev)
	mode := "ide"
	if demoMode {
		mode = "demo"
	}
	diag.Init(diag.Options{Version: version, Mode: mode, Mirror: dev && os.Getenv("GODE_MIRROR") != ""})
	defer diag.CloseLog()
	mygo.App.SetName(product.Name)
	if runtime.GOOS == "windows" {
		mygo.App.SetPath(mygo.PathUserData, diag.Home())
		workspace.TrashFunc = mygo.Shell.TrashItem
	}
	app.Version = version
	diag.WatchSignals()
	log.Info("启动编辑器", "version", version, "mode", mode, "dev", dev)

	store := prefs.Open(filepath.Join(diag.Home(), "settings.json"))
	if secondary || demoMode {
		local := prefs.Memory()
		if data, err := store.ExportJSON(); err == nil {
			_ = local.ImportPatch(data)
		}
		store = local
	}
	opts := app.Options{
		Palette: env("GODE_THEME", "paper"), Scheme: env("GODE_SCHEME", "a"),
		Screen: app.Screen(env("GODE_SCREEN", "work")), Prefs: store,
		Secondary: secondary, Demo: demoMode, SessionHome: diag.Home(),
	}
	if dev {
		opts.DevBadge = "开发版"
	}
	if demoMode {
		opts.DevBadge = "编辑器演示"
	}
	a := app.New(opts)
	if demoMode {
		a.SeedDemoExtras()
		if os.Getenv("GODE_WS") != "" {
			a.ActivateWorkspace("ws-fullstack")
		}
	} else {
		if !secondary {
			a.SetRegistry(projects.Open(filepath.Join(diag.Home(), "workspaces.json")))
		}
		if project == "" {
			project = os.Getenv("GODE_PROJECT")
		}
		if project != "" {
			a.OpenRecentProject(project)
		} else if len(paths) == 0 && a.RestoreEnabled() && !a.ApplySavedRuntime() {
			a.OpenRecentProject(app.LastProject(store.Str))
		}
	}
	if opts.Screen == app.ScreenSettings {
		a.OpenSettingsTab(env("GODE_TAB", "appearance"))
	}
	installMenu := a.PrepareAppMenu()
	a.HoldExternalOpen(true)
	mygo.App.OnOpenFile(a.OpenExternalFile)
	for _, path := range paths {
		a.OpenExternalFile(path)
	}
	savedOnExit := false
	saveAndClose := func(reason string) {
		if savedOnExit {
			return
		}
		savedOnExit = true
		a.SaveRuntimeState()
		a.CloseTerminals()
		diag.CleanExit(reason)
	}
	mygo.App.WhenReady(func() {
		mygo.App.SetLanguages("zh-Hans")
		mygo.App.SetLocale("zh-Hans")
		a.InitNativeAppearance()
		windowOpts := mygo.WindowOptions{
			Title: a.NativeWindowTitle(), Width: envInt("GODE_WIN_W", 1280), Height: envInt("GODE_WIN_H", 800),
			X: envInt("GODE_WIN_X", 0), Y: envInt("GODE_WIN_Y", 0), MinWidth: 480, MinHeight: 560,
			StateKey: "main", TitleBarStyle: mygo.TitleBarHidden, Content: ui.View(a.View),
		}
		if secondary {
			windowOpts.StateKey = ""
		}
		switch runtime.GOOS {
		case "darwin":
			windowOpts.TrafficLightPosition = &mygo.Point{X: 14, Y: 11}
		case "windows":
			windowOpts.TitleBarHeight = 36
		}
		a.ConfigureWindowAppearance(&windowOpts)
		restoreRendererEnv := configureStartupRenderer(windowOpts.Vibrancy)
		win := mygo.NewWindow(windowOpts)
		if restoreRendererEnv != nil {
			win.OnReadyToShow(restoreRendererEnv)
			win.OnClosed(restoreRendererEnv)
		}
		a.SetWindow(win)
		a.WireReopen()
		installMenu()
		a.InitBrand()
		a.HoldExternalOpen(false)
		if virt != "" {
			a.ApplyStartupVirt(virt)
		}
		win.OnClosed(func() { saveAndClose("关闭窗口") })
		diag.Watchdog(func(done func()) { mygo.RunOnMain(done) }, 400*time.Millisecond, 3*time.Second)
		if spec := os.Getenv("GODE_ED"); spec != "" {
			time.AfterFunc(1500*time.Millisecond, func() {
				defer diag.Recover("启动后执行编辑器动作")
				win.Update(func() { a.EditorDemo(spec) })
			})
		}
		if !demoMode && !secondary {
			startChecks(a, win)
		}
	})
	mygo.App.OnQuitCanceled(func() {
		savedOnExit = false
		app.SetQuitting(false)
		diag.Rearm("取消退出")
	})
	mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
		if !savedOnExit && !a.PrepareQuit(event) {
			return
		}
		app.SetQuitting(true)
		saveAndClose("退出")
	})
	runErr := mygo.App.Run()
	a.SavePendingWindowAppearance()
	a.SavePendingShortcuts()
	a.SavePendingSettingPrefs()
	if runErr != nil {
		log.Error("运行失败", "err", runErr)
		os.Exit(1)
	}
}

func configureStartupRenderer(vibrancy mygo.Vibrancy) func() {
	if runtime.GOOS != "windows" || vibrancy != mygo.VibrancyNone {
		return nil
	}
	const gpuEnv = "MYGO_GPU"
	if _, explicit := os.LookupEnv(gpuEnv); explicit {
		return nil
	}
	if err := os.Setenv(gpuEnv, "0"); err != nil {
		log.Warn("无法选择低内存渲染，沿用框架默认路径", "err", err)
		return nil
	}
	log.Debug("窗口采用低内存渲染")
	return sync.OnceFunc(func() {
		if err := os.Unsetenv(gpuEnv); err != nil {
			log.Warn("无法恢复渲染环境", "err", err)
		}
	})
}

func startChecks(a *app.App, win *mygo.Window) {
	go func() {
		defer diag.Recover("仓库和更新检查")
		fetch := time.NewTicker(5 * time.Minute)
		update := time.NewTimer(25 * time.Second)
		defer fetch.Stop()
		defer update.Stop()
		for {
			select {
			case <-fetch.C:
				win.Update(a.ScmFetchTick)
			case <-update.C:
				win.Update(a.AutoUpdateTick)
				update.Reset(app.UpdateAutoCheckEvery)
			}
		}
	}()
}
