package app

import (
	"errors"
	"os"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
	"gode/internal/workspace"
)

// 文件树里的新建 / 重命名 / 删除(设计稿 drag-more「文件操作」一节):
// 新建与重命名用树里的行内输入框,删除走确认框并移到废纸篓。

// fileOp 是文件树行内输入的状态。
type fileOp struct {
	kind     string // "new" | "newdir" | "rename" | ""(没有)
	dir      string // 新建:放在哪个文件夹里(相对项目根,"" = 根)
	path     string // 重命名:被改名的路径
	buf      string
	ext      string // 重命名时保留的扩展名
	err      string // 失败原因(不关闭输入行,显示在行下面)
	focus    bool
	create   *treeCreation
	demoEnd  time.Time
	locate   *treeCreateTarget
	fallback bool
}

func (o fileOp) active() bool { return o.kind != "" }

func (o fileOp) creating() bool { return o.create != nil || !o.demoEnd.IsZero() }

func (o fileOp) newEntry() bool { return o.kind == "new" || o.kind == "newdir" }

// mutable 当前文件系统能不能改;不能返回原因。
func (a *App) mutable() (workspace.Mutable, string) {
	if !a.hasEditorProject() {
		return nil, "请先打开项目文件夹"
	}
	if m, ok := workspace.Unwrap(a.ide.fs).(workspace.Mutable); ok { // 先拆掉 WithExternal 包装,否则会被判成只读
		return m, ""
	}
	return nil, "这个项目是只读的"
}

func parentDir(p string) string {
	d := path.Dir(p)
	if d == "." || d == "/" {
		return ""
	}
	return d
}

// beginNew 在文件夹 dir 里开始新建(isDir = 新建文件夹),并展开它。
func (a *App) beginNew(dir string, isDir bool) {
	a.startTreeCreate(treeCreateTarget{path: dir}, isDir)
}

func (a *App) beginNewAtSelection(isDir bool) {
	a.startTreeCreate(treeCreateTarget{path: a.ide.sel, selection: true}, isDir)
}

func (a *App) startTreeCreate(target treeCreateTarget, isDir bool) {
	kind := "new"
	if isDir {
		kind = "newdir"
	}
	a.beginFileOp(fileOp{kind: kind, locate: &target}, "")
}

// beginRenameFile 开始重命名一个文件 / 文件夹。
func (a *App) beginRenameFile(p string) {
	base := path.Base(p)
	a.beginFileOp(fileOp{kind: "rename", path: p, buf: base, ext: path.Ext(base)}, parentDir(p))
}

func (a *App) beginFileOp(operation fileOp, parent string) {
	if a.fo.creating() {
		a.toast = "正在创建，请稍候"
		return
	}
	if _, why := a.mutable(); why != "" {
		a.toast = why
		return
	}
	a.showFileTree()
	a.filesFocus, a.focusEditor = true, nil
	d := a.ide
	d.rootShut, d.fltOpen, d.revealTo = false, false, ""
	d.resetTreeFilter()
	for dir := parent; dir != ""; dir = parentDir(dir) {
		d.open[dir] = true
	}
	operation.focus = true
	a.fo = operation
	a.resolveCreateTarget()
	uxLog.Info("文件树开始命名", "操作", operation.kind, "目录", a.fo.dir)
}

// opErrText 把文件系统的错误翻成界面上的一句话。
func opErrText(err error, name string) string {
	switch {
	case errors.Is(err, workspace.ErrExist):
		return "已存在同名文件「" + name + "」"
	case errors.Is(err, os.ErrPermission):
		return "没有权限"
	case errors.Is(err, os.ErrNotExist):
		return "找不到原文件(可能已被删除)"
	}
	return strings.TrimPrefix(err.Error(), workspace.ErrName.Error()+":")
}

// commitFileOp 提交行内输入:成功关闭输入行,失败留着并显示原因。
func (a *App) commitFileOp() {
	o := a.fo
	mu, why := a.mutable()
	if why != "" {
		a.fo.err = why
		return
	}
	name := strings.TrimSpace(o.buf)
	switch o.kind {
	case "new", "newdir":
		a.createTreeEntry(mu, name)
	case "rename":
		if a.ide.savingUnder(o.path) {
			a.fo.err = "文件正在保存，请稍后重试"
			return
		}
		if err := workspace.ValidName(name); err != nil {
			a.fo.err = opErrText(err, name)
			return
		}
		// 输入框里就是完整文件名(默认只选中主名部分):输入什么就是什么,不再自动补回原扩展名,
		// 否则 main.go → main.rs 会变成 main.rs.go,也没法把扩展名去掉
		fullName := name
		if fullName == path.Base(o.path) {
			a.fo = fileOp{}
			return
		}
		to := path.Join(parentDir(o.path), fullName)
		if err := mu.Rename(o.path, to); err != nil {
			a.fo.err = opErrText(err, name)
			uxLog.Warn("重命名失败", "from", o.path, "to", to, "err", err)
			return
		}
		uxLog.Info("重命名", "from", o.path, "to", to)
		a.fo = fileOp{}
		a.renameTabs(o.path, to)
		a.afterFileChange()
		a.toast = "已重命名为 " + name
	}
}

// moveFile 把文件 / 文件夹移到另一个文件夹下(拖放)。
func (a *App) moveFile(from, dir string) {
	if a.ide.savingUnder(from) {
		a.toast = "文件正在保存，请稍后重试"
		return
	}
	mu, why := a.mutable()
	if why != "" {
		a.toast = why
		return
	}
	if from == dir || strings.HasPrefix(dir+"/", from+"/") {
		a.toast = "不能移到自己的子文件夹里"
		return
	}
	to := path.Join(dir, path.Base(from))
	if err := mu.Rename(from, to); err != nil {
		a.toast = opErrText(err, path.Base(to))
		return
	}
	a.renameTabs(from, to)
	a.afterFileChange()
	a.toast = "已移动到 " + dir
}

// afterFileChange 磁盘上的文件结构变了:清树缓存、符号索引,刷新 Git 状态。
func (a *App) afterFileChange() {
	a.ide.dropLists()
	a.ide.invalidate()
	a.scmRefresh()
}

// renameTabs 文件 / 文件夹改名后,已打开的标签跟着改路径(保留未保存的修改);差异标签关掉。
func (a *App) renameTabs(from, to string) {
	d := a.ide
	remap := func(p string) (string, bool) {
		if p == from {
			return to, true
		}
		if strings.HasPrefix(p, from+"/") {
			return to + strings.TrimPrefix(p, from), true
		}
		return p, false
	}
	var drop []string
	var reopen []*ideTab
	reload := false
	for _, tb := range a.allFileTabs() {
		if tb.virt != "" {
			continue
		}
		np, ok := remap(tb.path)
		if !ok {
			continue
		}
		if tb.diff {
			drop = append(drop, tb.id)
			continue
		}
		if tb.id == d.active {
			d.active = np
		}
		if tb.id == d.active2 {
			d.active2 = np
		}
		if tb.textLoad != nil {
			d.detachTextLoad(tb)
			reopen = append(reopen, tb)
		}
		a.closeLanguageFile(tb.path)
		tb.languageSession = nil
		tb.id, tb.path, tb.hooked = np, np, false
		tb.syncFileLanguage()
		reload = reload || tb.restoring
	}
	for _, id := range drop {
		a.closeWsTab(id)
	}
	for _, tab := range reopen {
		a.startTextOpen(tab)
	}
	if np, ok := remap(d.sel); ok {
		d.sel = np
	}
	for i, p := range d.closed {
		if np, ok := remap(p); ok {
			d.closed[i] = np
		}
	}
	if d.open[from] {
		delete(d.open, from)
		d.open[to] = true
	}
	if reload {
		a.loadRestoringTabs()
	}
}

// askDelete 弹确认框,确认后把文件 / 文件夹移到废纸篓。
func (a *App) askDelete(p string, dir bool) {
	mu, why := a.mutable()
	if why != "" {
		a.toast = why
		return
	}
	name := path.Base(p)
	body := "可以在访达的废纸篓里放回原处。"
	if a.proj == "" {
		body = "演示数据:直接从内存项目里移除,没有废纸篓。"
	}
	title := "把 " + name + " 移到废纸篓?"
	if dir {
		if n := mu.Count(p); n > 0 {
			title = "把文件夹 " + name + "(连同里面的 " + itoa(n) + " 个文件)移到废纸篓?"
		}
	}
	dirty := 0
	for _, tb := range a.ide.tabs {
		if tb.virt == "" && !tb.diff && (tb.path == p || strings.HasPrefix(tb.path, p+"/")) && tb.dirty() {
			dirty++
		}
	}
	if dirty > 0 {
		body += "\n其中有 " + itoa(dirty) + " 个标签含未保存的修改,删除后这些修改会丢失。"
	} else {
		body += "已打开的标签会关闭。"
	}
	a.confirmDlg(desktopLabel(title), desktopLabel(body), desktopLabel(map[bool]string{true: "移除", false: "移到废纸篓"}[a.proj == ""]), true, func() { a.deleteFile(p) })
}

func (a *App) deleteFile(p string) {
	if a.ide.savingUnder(p) {
		a.toast = "文件正在保存，请稍后重试"
		return
	}
	mu, why := a.mutable()
	if why != "" {
		a.toast = why
		return
	}
	a.bg("delete-file", func() func() {
		err := mu.Remove(p)
		return func() {
			if err != nil {
				a.toast = "删除失败:" + opErrText(err, path.Base(p))
				uxLog.Warn("删除失败", "path", p, "err", err)
				return
			}
			uxLog.Info("移到废纸篓", "path", p)
			var ids []string
			for _, tb := range a.ide.tabs {
				if tb.virt == "" && (tb.path == p || strings.HasPrefix(tb.path, p+"/")) {
					ids = append(ids, tb.id)
				}
			}
			for _, id := range ids {
				a.closeWsTab(id)
			}
			// 刚关掉的标签不算「最近关闭」:文件已经不在了
			a.ide.closed = filterOut(a.ide.closed, p)
			if a.ide.sel == p || strings.HasPrefix(a.ide.sel, p+"/") {
				a.ide.sel = ""
			}
			delete(a.ide.open, p)
			a.afterFileChange()
			a.toast = desktopLabel("已移到废纸篓:") + path.Base(p)
			if a.proj == "" {
				a.toast = "已移除(演示数据):" + path.Base(p)
			}
		}
	})
}

func filterOut(list []string, p string) []string {
	out := list[:0]
	for _, x := range list {
		if x != p && !strings.HasPrefix(x, p+"/") {
			out = append(out, x)
		}
	}
	return out
}

// fileOpInput 是树里的行内输入框(新建 / 重命名共用):⏎ 提交,Esc 或点别处取消。
// 重命名时输入框显示完整文件名,默认只选中不含扩展名的主名部分。
func (a *App) fileOpInput(c *ui.Context, depth int, isDir bool) {
	t := a.tk
	requestFocus := a.fo.focus
	key := "fo-" + a.fo.kind + "-" + a.fo.dir + a.fo.path
	column := ui.Column(c.Key(key + "-col")).FillWidth().Shrink(0)
	column.Children(func() {
		indent := 6 + float32(depth)*14
		ui.Row(c).Key(key + "-row").Height(theme.Px(24)).PaddingStart(indent).PaddingEnd(6).Gap(6).AlignItems(ui.Center).Children(func() {
			label := "文件名"
			if isDir {
				label = "文件夹名"
				a.folderMark(c, a.fo.buf, a.fo.kind == "rename" && a.ide.open[a.fo.path], t.Tx3)
			} else {
				a.fileMark(c, a.fo.buf, kit.S16)
			}
			if a.fo.creating() {
				a.fo.focus = false
				a.treeNameLabel(c, a.fo.buf, isDir, "")
				ui.Text(c, "正在创建…").FontSize(theme.FsCap).TextColor(t.Tx3).Shrink(0)
				return
			}
			box := ui.Row(c).Key(key+"-box").Grow(1).MinWidth(0).Height(theme.Px(20)).PaddingX(6).AlignItems(ui.Center).
				Background(t.Fill1).Radius(t.RSm()).Border(1, t.Ac)
			box.Children(func() {
				previous := a.fo.buf
				in := treeNameFont(ui.TextInputBase(c.Key(key), &a.fo.buf), false).Grow(1).MinWidth(0).Label(label).Placeholder(label).
					Background(ui.Transparent).BorderWidth(0).Padding(0).FocusRing(false)
				if requestFocus {
					in.Focus(ui.FocusOptions{PreventScroll: true})
					a.fo.focus = false
					if a.fo.kind == "rename" {
						if length := utf8.RuneCountInString(strings.TrimSuffix(a.fo.buf, a.fo.ext)); length > 0 {
							in.SetTextSelection(0, length)
						}
					}
				}
				if a.fo.newEntry() {
					in.OnTextKey(func(event ui.TextKey) bool {
						if event.Key != ui.KeyEnter || event.Mods != 0 {
							return false
						}
						if a.fo.newEntry() && !a.fo.creating() {
							a.fo.buf = event.Text()
							a.commitFileOp()
						}
						return true
					})
				}
				in.OnChange(func() {
					if a.fo.buf != previous {
						a.fo.err = ""
					}
				})
				in.OnSubmit(a.commitFileOp)
				if !in.Composing() {
					in.OnShortcut(0, ui.KeyEscape, func() { a.fo = fileOp{} })
				}
			})
		})
		nameStart := indent + theme.Px(kit.S16) + 6
		if a.fo.locate != nil {
			ui.Text(c, "正在定位创建位置…").FontSize(theme.FsCap).TextColor(t.Tx3).PaddingStart(nameStart)
		} else if a.fo.fallback {
			destination := a.fo.dir
			if destination == "" {
				destination = "项目根目录"
			}
			ui.Text(c, "创建位置："+destination).FontSize(theme.FsCap).TextColor(t.Tx2).PaddingStart(nameStart).Tooltip(destination)
		}
		if a.fo.err != "" {
			ui.Text(c, a.fo.err).FontSize(theme.FsCap).TextColor(t.Err).PaddingStart(nameStart).Margin(1, 0, 3, 0)
		}
	})
	if !a.fo.creating() && !requestFocus && (column.PressedOutside() || a.fo.kind == "rename" && column.FocusLeft()) {
		a.fo = fileOp{}
	}
}
