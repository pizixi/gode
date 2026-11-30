package app

import (
	"path"
	"strings"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
)

const pMdAssets = "editor.mdAssets" // 拖入 / 粘贴图片的默认相对目录

var mdImgLog = diag.L("edit.mdimg")

// mdAssetDir 返回当前项目里存放 Markdown 图片的相对目录。
func (a *App) mdAssetDir() string {
	d := strings.Trim(a.prefs.Str(pMdAssets, "docs/assets"), "/")
	if d == "" {
		d = "docs/assets"
	}
	return d
}

// insertMdImage 在光标处插入 Markdown 图片语法。
func (a *App) insertMdImage(tb *ideTab, rel string, alt string) {
	if tb == nil || tb.buf == nil || tb.st == nil {
		return
	}
	if alt == "" {
		alt = path.Base(rel)
	}
	snip := "![" + alt + "](" + rel + ")\n"
	off := tb.st.Cursor()
	tb.buf.Edit(editor.Edit{Start: off, End: off, Text: snip})
	tb.st.Select(off+len(snip), off+len(snip))
}
