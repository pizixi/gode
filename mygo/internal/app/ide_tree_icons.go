package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/matico"
	"gode/internal/theme"
)

func (a *App) folderMark(c *ui.Context, name string, expanded bool, color ui.Color) ui.Element {
	if a.prefs.Bool("appearance.fileIcons", true) && color == a.tk.Tx3 {
		if icon := matico.Folder(name, expanded); icon != nil {
			size := theme.Px(kit.S16)
			return ui.Image(c, icon).Size(size, size).Shrink(0).TextColor(color)
		}
	}
	return kit.Ic(c, treeFolderIcon(name, expanded), kit.S16).Shrink(0).TextColor(color)
}

func (a *App) treeFolderMark(c *ui.Context, row ui.Element, name string, expanded, fileParent bool, color ui.Color) {
	row.Expanded(expanded)
	icon := a.folderMark(c, name, expanded, color)
	if fileParent {
		const hint = "当前文件所在文件夹"
		row.Description(hint)
		icon.TextColor(a.tk.AcTx).Background(a.tk.AcSoft).Radius(a.tk.RSm()).Tooltip(hint)
	}
}

// treeFolderIcon 资源管理器与面包屑下拉共用的文件夹图标名(与线条图标表一致)。
func treeFolderIcon(name string, expanded bool) string {
	if expanded {
		return "folderOpen"
	}
	if name == ".git" {
		return "branch"
	}
	return "folder"
}
