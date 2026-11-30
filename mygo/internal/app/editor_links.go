package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *App) copyOut(text string, label ...string) {
	if text == "" {
		a.toast = "没有可复制的内容"
		return
	}
	if a.svc != (ui.Services{}) {
		a.svc.WriteClipboard(text)
	} else {
		a.copyText = text
	}
	a.flash("已复制" + strings.Join(label, ""))
}

func (a *App) openPathRef(ref string) bool {
	path, line, col := splitPathRef(ref)
	return a.openAnyFile(path, line, col)
}

func splitPathRef(ref string) (path string, line, col int) {
	path = ref
	for field := 0; field < 2; field++ {
		cut := strings.LastIndexByte(path, ':')
		if cut < 0 || (cut == 1 && path[0] >= 'A' && path[0] <= 'Z') || (cut == 1 && path[0] >= 'a' && path[0] <= 'z') {
			break
		}
		number, err := strconv.Atoi(path[cut+1:])
		if err != nil {
			break
		}
		path, line, col = path[:cut], number, line
	}
	return
}

func joinRef(path string, line int) string {
	if line > 0 {
		return path + ":" + strconv.Itoa(line)
	}
	return path
}

func (a *App) openURL(dest string) bool {
	if !ui.SafeToOpen(dest) || strings.HasPrefix(strings.ToLower(dest), "mailto:") {
		return false
	}
	if err := openSystemURL(dest); err != nil {
		log.Warn("打开浏览器失败", "err", err)
		a.flash("无法打开链接:" + err.Error())
	}
	return true
}

func (a *App) openMdLink(dest string) {
	if strings.HasPrefix(dest, "#") || a.openURL(dest) || a.openDirRef(dest) {
		return
	}
	if !a.openPathSmart(dest) {
		a.flash("找不到 " + dest)
	}
}

func (a *App) linkMenu(menu *ui.Menu, dest string) {
	if strings.HasPrefix(dest, "http") {
		if menuItem(menu, "在浏览器中打开").Chosen() {
			a.openURL(dest)
		}
		if menuItem(menu, "复制链接").Chosen() {
			a.copyOut(dest, "链接")
		}
		return
	}
	if menuItem(menu, "在工作区打开").Chosen() {
		a.openMdLink(dest)
	}
	if path, _, _ := splitPathRef(dest); path != "" {
		if abs, ok := a.resolveUserPath(path); ok && menuItem(menu, "在访达中显示").Chosen() {
			a.revealInFinder(abs)
		}
	}
	if menuItem(menu, "复制路径").Chosen() {
		a.copyOut(dest, "路径")
	}
}
