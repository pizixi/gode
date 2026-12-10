package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"gode/internal/diag"
	"gode/internal/product"
	"gode/internal/projects"
)

var nwLog = diag.L("newwindow")

const kRecentProjects = "general.recentProjects"

// ParseArgs 解析进程参数,返回是否从属新窗口、初始项目路径与虚拟标签说明(plan:ref)。
func ParseArgs() (secondary bool, project, virt string, paths []string) {
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--new-window":
			secondary = true
		case "--project":
			if i+1 < len(args) {
				i++
				project = args[i]
			}
		case "--virt":
			if i+1 < len(args) {
				i++
				virt = args[i]
			}
		case "--real", "--demo":
		case "--":
			return secondary, project, virt, append(paths, args[i+1:]...)
		default:
			if !strings.HasPrefix(args[i], "-") {
				paths = append(paths, args[i])
			}
		}
	}
	return secondary, project, virt, paths
}

// SpawnNewWindow 再起一个本应用进程(⇧⌘N)。
func (a *App) SpawnNewWindow(project string) {
	exe, err := os.Executable()
	if err != nil {
		nwLog.Warn("无法取得可执行文件路径", "err", err)
		return
	}
	args := []string{"--new-window"}
	if project != "" {
		args = append(args, "--project", project)
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = os.Environ()
	if a.win != nil {
		b := a.win.Bounds()
		off := 32
		cmd.Env = append(cmd.Env,
			"GODE_WIN_W="+strconv.Itoa(b.Width),
			"GODE_WIN_H="+strconv.Itoa(b.Height),
			"GODE_WIN_X="+strconv.Itoa(b.X+off),
			"GODE_WIN_Y="+strconv.Itoa(b.Y+off),
		)
	}
	nwLog.Info("打开新窗口", "project", project)
	if err := cmd.Start(); err != nil {
		nwLog.Warn("启动新窗口失败", "err", err)
		a.toast = "无法打开新窗口"
	}
}

func (a *App) noteRecentProject(dir string) {
	if a.secondary || dir == "" || a.prefs == nil {
		return
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	raw := a.prefs.Str(kRecentProjects, "")
	var list []string
	for _, p := range strings.Split(raw, "\n") {
		p = strings.TrimSpace(p)
		if p != "" && p != abs {
			list = append(list, p)
		}
	}
	list = append([]string{abs}, list...)
	if len(list) > 12 {
		list = list[:12]
	}
	a.prefs.Set(kRecentProjects, strings.Join(list, "\n"))
}

// LastProject 启动时恢复「上次选中的项目」:最近项目列表(每次切换项目都会把它挪到最前)里第一个仍存在的目录;没有返回空串。
func LastProject(get func(key, def string) string) string {
	for _, p := range strings.Split(get(kRecentProjects, ""), "\n") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	return ""
}

func (a *App) recentProjects() []string {
	if a.prefs == nil {
		return nil
	}
	raw := a.prefs.Str(kRecentProjects, "")
	var out []string
	for _, p := range strings.Split(raw, "\n") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		// 目录已被删除(临时目录等)就不再列在「最近项目」里。
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			continue
		}
		out = append(out, p)
	}
	return out
}

// OpenRecentProject 打开最近项目之一。
func (a *App) OpenRecentProject(path string) {
	path = projects.Clean(path)
	a.selectProject(path, func() {
		nwLog.Info("打开最近项目", "path", path)
		if a.reg != nil && !a.reg.HasProject(path) {
			if _, err := a.reg.AddProject(path); err != nil {
				nwLog.Warn("添加最近项目失败", "err", err)
			}
		}
		a.screen = ScreenWork
	})
}

// appMenuItems 为系统菜单和 Windows 顶栏下拉生成同一份菜单定义。
func (a *App) appMenuItems(projects []string) []*mygo.MenuItem {
	recent := func() []*mygo.MenuItem {
		var items []*mygo.MenuItem
		for _, p := range projects {
			items = append(items, &mygo.MenuItem{
				Label:    filepath.Base(p),
				Subtitle: p,
				Click:    func(*mygo.MenuItem, *mygo.Window) { a.OpenRecentProject(p) },
			})
		}
		if len(items) == 0 {
			items = append(items, &mygo.MenuItem{Label: "尚无最近项目", Disabled: true})
		}
		return items
	}
	// 快捷键由应用内按用户设置分发(可改键),所以这里的自定义项不挂 Accelerator,避免与改键后的绑定冲突;
	// 系统标准项(编辑 / 窗口 / 退出 / 隐藏…)用 Role,自带本地化文案与快捷键。
	settings := func(tab string) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { a.openSettings(tab) }
	}
	fileMenu := []*mygo.MenuItem{
		{Label: "打开文件…", Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) { a.pickFiles() }},
		{Label: "打开文件夹…", Click: func(*mygo.MenuItem, *mygo.Window) { a.pickProject() }},
	}
	if !a.secondary {
		fileMenu = append(fileMenu,
			&mygo.MenuItem{Label: "新建窗口", Accelerator: "CmdOrCtrl+Shift+N", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.SpawnNewWindow(a.proj)
			}},
			&mygo.MenuItem{Type: mygo.MenuItemSeparator},
			&mygo.MenuItem{Label: "打开最近的项目", Submenu: recent()},
		)
	}
	fileMenu = append(fileMenu,
		&mygo.MenuItem{Type: mygo.MenuItemSeparator},
		// 不用 RoleClose(它直接关窗口):⌘W 先看你在哪——在编辑器 / 终端的标签里只关标签,否则才关窗口(close_ctx.go)。
		// ⌘W 是系统约定的键位,不进可改键的快捷键表,所以挂在菜单上。
		&mygo.MenuItem{Label: "关闭", Accelerator: "CmdOrCtrl+W", Click: func(*mygo.MenuItem, *mygo.Window) { a.closeHere() }},
	)
	settingsItem := &mygo.MenuItem{Label: "设置…", Click: func(*mygo.MenuItem, *mygo.Window) {
		tab := a.setTab
		if tab == "" {
			tab = "general"
		}
		a.openSettings(tab)
	}}
	appMenu := []*mygo.MenuItem{
		{Role: mygo.RoleAbout},
		mygo.Separator(),
		settingsItem,
		mygo.Separator(),
		{Role: mygo.RoleServices},
		mygo.Separator(),
		{Role: mygo.RoleHide},
		{Role: mygo.RoleHideOthers},
		{Role: mygo.RoleUnhide},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	}
	appLabel := product.Name
	helpRole := mygo.RoleHelp
	windowMenu := &mygo.MenuItem{Role: mygo.RoleWindowMenu}
	if runtime.GOOS == "windows" {
		appLabel = titleAppMenu
		appMenu = []*mygo.MenuItem{
			{Label: "关于 " + product.Name, Click: settings("about")},
			settingsItem,
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}
		helpRole = ""
		windowMenu = &mygo.MenuItem{Label: "窗口", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleMinimize},
			{Label: "关闭窗口", Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				if win != nil {
					win.Close()
				}
			}},
		}}
	}
	return []*mygo.MenuItem{
		{Label: appLabel, Submenu: appMenu},
		{Label: "文件", Submenu: fileMenu},
		{Role: mygo.RoleEditMenu},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			{Label: "命令面板…", Click: func(*mygo.MenuItem, *mygo.Window) { a.openPalette() }},
			{Label: "文件", Click: func(*mygo.MenuItem, *mygo.Window) { a.switchNav("files") }},
			{Label: "搜索", Click: func(*mygo.MenuItem, *mygo.Window) { a.OpenSearch() }},
			{Label: "源代码管理", Click: func(*mygo.MenuItem, *mygo.Window) { a.OpenSCM() }},
			{Label: "切换右侧面板", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleRightPanel() }},
			{Label: "在右侧显示文件树", Click: func(*mygo.MenuItem, *mygo.Window) { a.openRightFiles() }},
			{Label: "在右侧打开终端", Click: func(*mygo.MenuItem, *mygo.Window) { a.openRightTerminal() }},
			{Type: mygo.MenuItemSeparator},
			{Role: mygo.RoleToggleFullScreen},
		}},
		windowMenu,
		{Label: "帮助", Role: helpRole, Submenu: []*mygo.MenuItem{
			{Label: "快捷键", Click: settings("shortcuts")},
			{Label: "检查更新", Click: settings("about")},
			{Label: "隐私与诊断", Click: settings("privacy")},
		}},
	}
}

// PrepareAppMenu 在启动窗口前扫描最近项目,返回主线程安装菜单的回调。
func (a *App) PrepareAppMenu() func() {
	var recent []string
	if !a.secondary {
		defer diag.SpanSlow("newwindow", "读取最近项目", 30*time.Millisecond)()
		recent = a.recentProjects()
	}
	return func() {
		menu := mygo.NewMenu(a.appMenuItems(recent))
		if runtime.GOOS == "windows" {
			a.winMenus.items = menu.Items()
		}
		mygo.App.SetMenu(menu)
		a.redraw()
	}
}

// InitBrand 供 main 调用:应用系统窗口图标与 Dock 图标。
func (a *App) InitBrand() { a.initBrand() }
