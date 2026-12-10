package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"gode/internal/kit"
)

// compactFolderTail 若从 start 起只有单子文件夹链,返回链尾路径与合并标签 a/b/c。
func (d *ide) compactFolderTail(start, stop string) (tail, label string, ok bool) {
	if d.fltActive() { // 过滤时展开结构,不合并
		return start, "", false
	}
	cur := start
	for cur != stop {
		entries := d.listing(cur)
		if len(entries) != 1 || !entries[0].Dir {
			break
		}
		cur = entries[0].Path
	}
	if cur == start {
		return start, "", false
	}
	return cur, cur[strings.LastIndexByte(start, '/')+1:], true
}

func (a *App) treeCompactRow(c *ui.Context, line treeLine, row int, fileDir string) {
	d := a.ide
	tail := line.tail
	expanded := d.open[tail]
	on := line.represents(d.sel)
	r := a.treeNavDrop(kit.RowEl(c.Key("tr-cmp-"+tail), on), row).PaddingStart(6 + float32(line.depth)*14).Gap(6)
	kit.CtxMenu(r, func(m *ui.Menu) { a.treeMenu(m, tail, true) })
	if r.Clicked() {
		a.filesFocus = true
		d.sel = tail
		d.open[tail] = !expanded
	}
	r.Children(func() {
		if on {
			kit.SelBar(c)
		}
		a.treeDisclosure(c, r, expanded, line.represents(fileDir))
		kit.Ic(c, "folder", kit.S14)
		ui.Text(c, line.label).Grow(1).SingleLine().FontFeatures("tnum")
	})
}
