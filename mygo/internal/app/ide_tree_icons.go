package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
)

func (a *App) treeDisclosure(c *ui.Context, row ui.Element, expanded, fileParent bool) {
	icon := "chevR"
	if expanded {
		icon = "chevD"
	}
	arrow := kit.Ic(c, icon, kit.S12).TextColor(a.tk.Tx3)
	if fileParent {
		const hint = "当前文件所在文件夹"
		row.Description(hint)
		arrow.TextColor(a.tk.AcTx).Background(a.tk.AcSoft).Radius(a.tk.RSm()).Tooltip(hint)
	}
}

// treeFolderIcon 资源管理器与面包屑下拉共用的文件夹图标名(与线条图标表一致)。
func treeFolderIcon(name string) string {
	switch name {
	case ".git":
		return "branch"
	case "node_modules", "vendor", "target", "dist", "build":
		return "folder"
	case "src", "lib", "test", "tests":
		return "folder"
	default:
		return "folder"
	}
}
