package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/projects"
)

// 右键菜单补全(设计稿 menus / drag-more 页):Markdown 标签「···」附加项、
// 多根工作区顶层文件夹的专属菜单项。不可用的项置灰并写明原因。

// ───────── Markdown 标签 ···(同标签条,附加) ─────────

// mdMenuItems 在标签条「···」里追加 Markdown 专属项:切换所见即所得 / 源码、只读预览状态、格式化文档。
// 当前标签不是 Markdown 时什么也不加。
func (a *App) mdMenuItems(m *ui.Menu) {
	tb := a.ide.cur()
	if tb == nil || tb.buf == nil || !isMarkdownFile(tb.path) {
		return
	}
	m.Separator()
	src := a.mdSource(tb)
	label := "切换为源码"
	if src {
		label = "切换为预览"
	}
	if menuItem(m, label).Chosen() {
		a.setMdMode(tb, !src)
	}
	autoRO := tb.md != nil && tb.md.unsafe != ""
	manualRO := tb.md != nil && tb.md.readOnly
	roOn := !src && (autoRO || manualRO)
	why := "开启后预览只浏览、不编辑;再次点击恢复"
	if autoRO {
		why = "含 " + tb.md.unsafe + ",在预览里编辑会改写它,所以自动只读;切到源码再编辑"
	}
	it := menuItem(m, "只读预览").Icon(kit.MenuIcon("eye")).Checked(roOn).Tooltip(why)
	if src {
		it = it.Disabled(true).Tooltip("源码视图下请直接编辑文本")
	} else if autoRO {
		it = it.Disabled(true)
	} else if it.Chosen() {
		a.toggleMdReadOnly(tb)
	}
	if menuItem(m, "格式化文档  ⇧⌥F").Chosen() {
		a.formatDoc()
	}
}

// ───────── 多根:顶层文件夹 ─────────

// rootRepoIdx 文件树顶层节点名 → 仓库条目序号(只认工作区成员本身,不含嵌套仓库);-1 = 不是顶层文件夹。
func (a *App) rootRepoIdx(name string) int {
	for i, e := range a.repos {
		if e.kind == "" && e.name == name {
			return i
		}
	}
	return -1
}

// rootFolderItems 是多根顶层文件夹右键菜单的专属上半段:在源代码管理中查看。
func (a *App) rootFolderItems(m *ui.Menu, name string) {
	i := a.rootRepoIdx(name)
	if i < 0 {
		return
	}
	e := a.repos[i]
	noRepo := e.checked && e.repo == nil
	scmWhy := map[bool]string{true: "这个文件夹还不是 Git 仓库(在源代码管理总览里可以初始化)"}[noRepo]
	if menuItem(m, "在源代码管理中查看").Disabled(!e.checked).Tooltip(map[bool]string{true: "正在探测这个文件夹是不是仓库"}[!e.checked]).Chosen() {
		a.setActiveRepo(i)
		a.OpenSCM()
		if scmWhy != "" {
			a.toast = scmWhy
		}
	}
}

// rootFolderRemove 是多根顶层文件夹右键菜单最底部的危险项:从工作区移出(只改工作区列表,不删磁盘文件)。
func (a *App) rootFolderRemove(m *ui.Menu, name string) {
	i := a.rootRepoIdx(name)
	if i < 0 || a.ws == nil {
		return
	}
	why := ""
	switch {
	case len(a.ws.Folders) <= 2:
		why = "工作区至少需要 2 个文件夹"
	}
	e := a.repos[i]
	if menuItem(m, "从工作区移出…").Danger().Disabled(why != "").Tooltip(why).Chosen() {
		a.confirmDlg("把「"+e.name+"」移出工作区?", "不会删除磁盘文件或 Git 仓库。之后可在「编辑工作区」重新添加。", "移出", true, func() {
			a.removeFolderFromWs(e.dir)
		})
	}
}

// wsFolderIdx 在使用中的工作区里按路径找文件夹序号(找不到 -1)。
func (a *App) wsFolderIdx(w projects.Workspace, dir string) int {
	for i, f := range w.Folders {
		if projects.Clean(f.Path) == projects.Clean(dir) {
			return i
		}
	}
	return -1
}

// removeFolderFromWs 把 dir 对应的文件夹从使用中的工作区移出。
func (a *App) removeFolderFromWs(dir string) {
	id := a.activeWsID()
	if id == "" {
		return
	}
	done := false
	a.toast = ""
	a.wsMutate(id, func(w *projects.Workspace) {
		if k := a.wsFolderIdx(*w, dir); k >= 0 && len(w.Folders) > 2 {
			w.Folders = append(w.Folders[:k:k], w.Folders[k+1:]...)
			done = true
		}
	})
	if done && a.toast == "" {
		uxLog.Info("从工作区移出文件夹", "dir", dir)
		a.toast = "已从工作区移出"
	}
}
