package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/workspace"
)

// 各处「···」与右键菜单(设计稿 drag-more「···」菜单盘点)。
// 原则:菜单只放这个对象上真的能做的事,顺序「主要动作 → 导航 → 复制 / 访达 → 危险操作」;
// 后端还没接的动作置灰并写明原因,不隐藏;菜单文案要稳定(选完后菜单会按同一份 build 重建)。

// ───────── 编辑器标签 ─────────

// closeTabsWhere 标签菜单只操作当前组，避免另一组的同名标签被一起关闭。
func (a *App) closeTabsWhere(keep func(tb *ideTab) bool) int {
	var closing []*ideTab
	tabs := a.ide.paneTabs(a.ide.paneSel)
	for i := len(tabs) - 1; i >= 0; i-- {
		if !keep(tabs[i]) {
			closing = append(closing, tabs[i])
		}
	}
	a.askCloseEditorTabs(closing)
	return len(closing)
}

func (a *App) askCloseEditorTabs(closing []*ideTab) {
	a.confirmLeaving("关闭标签", "关闭", closing, func() {
		for _, tab := range closing {
			a.closeEditorTab(tab)
		}
	})
}

// tabIndex 是当前焦点组里标签的下标(找不到 -1)。
func (a *App) tabIndex(id string) int {
	tabs := a.ide.paneTabs(a.ide.paneSel)
	for i, t := range tabs {
		if t.id == id {
			return i
		}
	}
	return -1
}

// isFileTab 是不是对应磁盘上一个文件的标签(文件或差异,不含虚拟标签)。
func isFileTab(tb *ideTab) bool { return tb != nil && tb.virt == "" && tb.path != "" }

// reopenClosed 重新打开最近关闭的一个文件标签(⇧⌘T / 标签条菜单)。
func (a *App) reopenClosed() {
	d := a.ide
	for len(d.closed) > 0 {
		p := d.closed[len(d.closed)-1]
		d.closed = d.closed[:len(d.closed)-1]
		if d.tab(p) != nil {
			continue
		}
		a.openPickedFile(p, true)
		uxLog.Info("重新打开已关闭的标签", "path", p)
		return
	}
	a.toast = "没有可以重新打开的标签"
}

// tabStripMenu 是标签条右侧「···」的菜单(与标签右键菜单里「关闭」一组一致)。
func (a *App) tabStripMenu(m *ui.Menu) {
	d := a.ide
	tabs := d.paneTabs(d.paneSel)
	saved := 0
	for _, tb := range tabs {
		if !tb.hasEdits() {
			saved++
		}
	}
	if menuItem(m, "关闭已保存").Disabled(saved == 0).Chosen() {
		a.closeTabsWhere(func(tb *ideTab) bool { return tb.hasEdits() })
	}
	if menuItem(m, "关闭全部").Disabled(len(tabs) == 0).Chosen() {
		a.closeTabsWhere(func(*ideTab) bool { return false })
	}
	m.Separator()
	if source := a.mdDefaultSource(); menuItem(m, "默认以所见即所得模式打开 Markdown").Checked(!source).Disabled(!a.persistPrefs()).Chosen() {
		var value any
		if source {
			a.toast = "Markdown 默认以所见即所得模式打开"
		} else {
			value = 1
			a.toast = "Markdown 默认以源码打开"
		}
		a.updateSettingPrefs(map[string]any{pMdView: value}, "偏好", pMdView)
	}
	if recent := a.prefs.Bool(pRecentTabs, false); menuItem(m, "按最近使用顺序切换标签").Checked(recent).Disabled(!a.persistPrefs()).Chosen() {
		a.updateSettingPrefs(map[string]any{pRecentTabs: !recent}, "标签顺序", pRecentTabs)
	}
	if show := a.prefs.Bool("editor.tabDirectories", false); menuItem(m, "同名标签显示目录").Checked(show).Disabled(!a.persistPrefs()).Chosen() {
		a.updateSettingPrefs(map[string]any{"editor.tabDirectories": !show}, "标签目录", "editor.tabDirectories")
	}
	if menuItem(m, "自动换行").Trailing(a.shortcutDisplay("wrap")).Checked(a.prefs.Bool(pEdWrap, false)).Chosen() {
		a.toggleWrap()
	}
	a.minimapMenuItem(m)
	m.Separator()
	if menuItem(m, "重新打开已关闭的标签").Trailing(a.shortcutDisplay("reopenTab")).Disabled(len(d.closed) == 0).Chosen() {
		a.reopenClosed()
	}
	m.Separator()
	if menuItem(m, "向右拆分").Trailing(a.shortcutDisplay("splitRight")).Chosen() {
		a.splitEditor(1)
	}
	if menuItem(m, "向下拆分").Trailing(a.shortcutDisplay("splitDown")).Chosen() {
		a.splitEditor(2)
	}
	if tb := d.cur(); tb != nil && isFileTab(tb) {
		if menuItem(m, "在侧边打开").Trailing("⌘⏎").Chosen() {
			a.openSide(tb.path, true)
		}
	}
	a.mdMenuItems(m)
	m.Separator()
	if menuItem(m, "复制所有标签路径").Disabled(len(d.tabs) == 0).Chosen() {
		var ps []string
		for _, tb := range d.tabs {
			if isFileTab(tb) {
				ps = append(ps, a.absPath(tb.path))
			}
		}
		a.copyText = strings.Join(ps, "\n")
		a.toast = "已复制 " + itoa(len(ps)) + " 个路径"
	}
}

// minimapMenuItem 是标签条「···」里的「显示迷你地图」勾选项:与设置 → 编辑器 → 迷你地图 → 显示迷你地图是同一个偏好
// (editor.minimap,默认开)。分栏窄于 600 时迷你地图自动让位,勾选项仍可改偏好,悬停说明为什么现在看不到。
func (a *App) minimapMenuItem(m *ui.Menu) {
	on := a.prefs.Bool(pMinimap, true)
	it := menuItem(m, "显示迷你地图").Checked(on)
	if on && a.wsNarrowMM(a.ide.cur()) {
		it.Tooltip("当前分栏窄于 600 px，拉宽后自动显示迷你地图")
	}
	if it.Chosen() {
		if on {
			a.prefs.Set(pMinimap, false)
		} else {
			a.prefs.Reset(pMinimap)
		}
		a.toast = map[bool]string{true: "已关闭迷你地图", false: "已显示迷你地图"}[on]
		uxLog.Info("切换迷你地图", "开", !on)
	}
}

// tabMenu 是一个标签的右键菜单。
func (a *App) tabMenu(m *ui.Menu, tb *ideTab) {
	d := a.ide
	tabs := d.paneTabs(d.paneSel)
	ix := a.tabIndex(tb.id)
	if menuItem(m, "关闭").Trailing("⌘W").Chosen() {
		a.askCloseEditorTab(tb)
	}
	if menuItem(m, "关闭其他").Disabled(len(tabs) < 2).Chosen() {
		a.closeTabsWhere(func(x *ideTab) bool { return x.id == tb.id || x.pinned })
	}
	if menuItem(m, "关闭右侧").Disabled(ix < 0 || ix >= len(tabs)-1).Chosen() {
		a.closeTabsWhere(func(x *ideTab) bool { return a.tabIndex(x.id) <= ix })
	}
	if menuItem(m, "向右拆分").Trailing(a.shortcutDisplay("splitRight")).Chosen() {
		a.splitEditor(1)
	}
	if menuItem(m, "向下拆分").Trailing(a.shortcutDisplay("splitDown")).Chosen() {
		a.splitEditor(2)
	}
	a.pinTabMenu(m, tb)
	if menuItem(m, "在侧边打开").Trailing("⌘⏎").Disabled(tb.isUntitled()).Chosen() {
		a.openSide(tb.path, true)
	}
	if menuItem(m, "在侧边预览").Disabled(tb.isUntitled()).Chosen() {
		a.openSide(tb.path, false)
	}
	if menuItem(m, "关闭已保存").Chosen() {
		a.closeTabsWhere(func(x *ideTab) bool { return x.hasEdits() })
	}
	if tb.isVirt() {
		m.Separator()
		a.virtMenu(m, tb)
		return
	}
	if !isFileTab(tb) {
		return
	}
	m.Separator()
	a.pathMenu(m, tb.path)
	it := menuItem(m, "在文件树中定位")
	if workspace.IsExternalPath(tb.path) {
		it.Disabled(true).Tooltip("工作区外的文件不在文件树里")
	} else if it.Chosen() {
		a.revealInTree(tb.path)
	}
	m.Separator()
	proj := a.proj
	if menuItem(m, "在新窗口中打开").Disabled(proj == "").Tooltip(map[bool]string{true: "演示模式没有真实项目目录"}[proj == ""]).Chosen() {
		a.SpawnNewWindow(proj)
	}
}

// pathMenu 是「复制路径 / 复制相对路径 / 在访达中显示」三项(标签、文件树共用)。
func (a *App) pathMenu(m *ui.Menu, rel string) {
	if menuItem(m, "复制路径").Chosen() {
		a.copyText = a.absPath(rel)
		a.toast = "已复制路径"
	}
	it := menuItem(m, "复制相对路径")
	if workspace.IsExternalPath(rel) {
		it.Disabled(true).Tooltip("已是绝对路径")
	} else if it.Chosen() {
		a.copyText = rel
		a.toast = "已复制相对路径"
	}
	dis := a.proj == ""
	if workspace.IsExternalPath(rel) {
		dis = false
	}
	if menuItem(m, "在访达中显示").Disabled(dis).Tooltip(map[bool]string{true: "演示模式没有真实目录"}[a.proj == "" && !workspace.IsExternalPath(rel)]).Chosen() {
		a.revealInFinder(a.absPath(rel))
	}
}

// revealInTree 在左栏文件树里定位文件:切到「文件」、展开各级目录并选中。
func (a *App) revealInTree(rel string) {
	a.showFileTree()
	parts := strings.Split(rel, "/")
	for i := 1; i < len(parts); i++ {
		a.ide.open[strings.Join(parts[:i], "/")] = true
	}
	a.ide.sel = rel
	a.ide.revealTo = rel
	uxLog.Info("在文件树中定位", "path", rel)
}

// ───────── 文件树 ─────────

func (a *App) treeMenu(m *ui.Menu, rel string, dir bool) {
	_, ro := a.mutable()
	into := rel // 文件夹里新建;文件上右键 = 建在同级
	if !dir {
		into = parentDir(rel)
	}
	top := !strings.Contains(rel, "/") && a.multiRoot() // 多根时顶层是工作区文件夹,只能在里面新建
	a.treeNewItems(m, treeCreateTarget{path: into})
	m.Separator()
	if top { // 多根顶层文件夹:先给「在源代码管理中查看」
		a.rootFolderItems(m, rel)
	}
	if !dir {
		a.treeFileActions(m, rel, false)
	} else {
		label := "在文件夹中搜索…"
		top := !strings.Contains(rel, "/")
		if a.multiRoot() && top {
			label = "仅在此文件夹搜索"
		}
		if menuItem(m, label).Chosen() {
			if a.multiRoot() { // 多根:第一段是文件夹名,先限定范围;更深的文件夹再叠一个包含规则
				first, _, _ := strings.Cut(rel, "/")
				a.setSearchScope(first)
				a.sr.inc, a.sr.showGlobs = "", false
				if !top {
					a.sr.inc, a.sr.showGlobs = rel+"/**", true
				}
			} else {
				a.sr.inc, a.sr.showGlobs = rel+"/**", true
			}
			a.OpenSearch()
		}
		if menuItem(m, "在此处打开终端").Disabled(a.proj == "").Tooltip(map[bool]string{true: "演示模式没有真实终端目录"}[a.proj == ""]).Chosen() {
			a.openTermAt(rel)
		}
	}
	m.Separator()
	a.treeClipMenu(m, rel, dir)
	m.Separator()
	if !top {
		if menuItem(m, "重命名…").Trailing("F2").Disabled(ro != "").Tooltip(ro).Chosen() {
			a.beginRenameFile(rel)
		}
		if menuItem(m, "移到废纸篓…").Trailing("⌘⌫").Disabled(ro != "").Tooltip(ro).Danger().Chosen() {
			a.askDelete(rel, dir)
		}
		m.Separator()
	}
	a.pathMenu(m, rel)
	if top { // 顶层文件夹没有「移到废纸篓」,最底部是危险项「从工作区移出」
		m.Separator()
		a.rootFolderRemove(m, rel)
	}
}

// openTermAt 在项目里某个目录新开一个终端标签并显示底部终端面板。
func (a *App) openTermAt(rel string) {
	a.newTerm()
	a.ide.tpc().cwd = a.absPath(rel)
	a.ide.bottomOpen, a.ide.bottomTab = true, "term"
	uxLog.Info("在目录中打开终端", "dir", rel)
}

func (a *App) treeNewItems(menu *ui.Menu, target treeCreateTarget) {
	_, reason := a.mutable()
	if reason == "" && a.fo.creating() {
		reason = "正在创建，请稍候"
	}
	for _, folder := range []bool{false, true} {
		label := "新建文件…"
		if folder {
			label = "新建文件夹…"
		}
		if !target.selection && target.path == "" && a.multiRoot() && len(a.repos) > 1 {
			menu.Submenu(label, func(sub *ui.Menu) {
				for _, root := range a.repos {
					if sub.Item(root.name).Chosen() {
						a.beginNew(root.name, folder)
					}
				}
			}).Icon(kit.MenuIcon(menuIconFor(label))).Disabled(reason != "").Tooltip(reason)
		} else if menuItem(menu, label).Disabled(reason != "").Tooltip(reason).Chosen() {
			a.startTreeCreate(target, folder)
		}
	}
}

func (a *App) treeRootMenu(m *ui.Menu) {
	a.treeNewItems(m, treeCreateTarget{})
	a.treeViewItems(m)
}

func (a *App) treeHeadMenu(m *ui.Menu) {
	a.treeNewItems(m, treeCreateTarget{path: a.ide.sel, selection: true})
	a.treeViewItems(m)
}

func (a *App) treeViewItems(m *ui.Menu) {
	m.Separator()
	if menuItem(m, "刷新").Chosen() {
		a.ide.dropLists()
	}
	if menuItem(m, "全部折叠").Disabled(a.treeOpenCount() == 0).Tooltip(map[bool]string{true: "没有展开的文件夹"}[a.treeOpenCount() == 0]).Chosen() {
		a.collapseTree()
	}
	if menuItem(m, "过滤文件").Checked(a.ide.fltOpen).Shortcut(ui.Cmd, ui.KeyF).Chosen() {
		a.toggleTreeFilter()
	}
	showHidden := a.prefs.Bool(pTreeHidden, true) // 勾选项,默认开:文件树显示 . 开头的文件 / 目录
	if menuItem(m, "显示隐藏文件").Checked(showHidden).Chosen() {
		a.setTreeHidden(!showHidden)
	}
	if enabled := a.fileNesting(); menuItem(m, "嵌套关联文件").Checked(enabled).Disabled(!a.persistPrefs()).Chosen() {
		key := pFileNesting
		if local := a.projectOptions[key]; local != "" && a.prefs.Has(local) {
			key = local
		}
		a.updateSettingPrefs(map[string]any{key: !enabled}, "文件树", pFileNesting)
		a.ide.revealed = ""
	}
	m.Separator()
	if menuItem(m, "在访达中显示项目").Disabled(a.proj == "").Tooltip(map[bool]string{true: "演示模式没有真实目录"}[a.proj == ""]).Chosen() {
		a.revealInFinder(a.proj)
	}
}
