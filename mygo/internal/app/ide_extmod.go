package app

import (
	"errors"
	"os"
	"path"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
	"gode/internal/workspace"
)

var extmodLog = diag.L("ide.extmod")

type diskSnap struct {
	mod  time.Time
	size int64
}

const (
	extmodPollFast = time.Second
	extmodPollSlow = 5 * time.Second
)

// diskBacked 判断给定路径是实际磁盘文件还是内存沙盒内容。
func diskBacked(fs workspace.FS, path string) bool {
	switch fs := fs.(type) {
	case *workspace.OS:
		return true
	case *workspace.WithExternal:
		return workspace.IsExternalPath(path) || diskBacked(fs.Base(), path)
	case *workspace.Multi:
		i, rel, ok := fs.Split(path)
		return ok && diskBacked(fs.Roots()[i].FS, rel)
	default:
		return false
	}
}

// extmodParticipates 差异 / 虚拟 / 无缓冲区 / 无路径的标签不参与轮询。
func extmodParticipates(tb *ideTab) bool {
	if tb == nil || tb.diff || tb.virt != "" || tb.buf == nil || tb.path == "" || tb.err != "" {
		return false
	}
	return true
}

func (a *App) recordDiskSnap(tb *ideTab) {
	if !extmodParticipates(tb) || !diskBacked(a.ide.fs, tb.path) {
		return
	}
	st, err := os.Stat(a.ide.fs.Abs(tb.path))
	if err != nil {
		return
	}
	a.setDiskSnap(tb.path, diskSnap{mod: st.ModTime(), size: st.Size()})
}

func (a *App) setDiskSnap(p string, s diskSnap) {
	d := a.ide
	if d.diskSnaps == nil {
		d.diskSnaps = map[string]diskSnap{}
	}
	d.diskSnaps[p] = s
}

func (a *App) extmodTick() {
	if a.win == nil || a.screen != ScreenWork {
		return
	}
	focused := a.win.IsFocused()
	d := a.ide
	if focused && !d.extmodFocus {
		d.extmodLast = time.Time{}
	}
	d.extmodFocus = focused
	now := a.now()
	interval := extmodPollSlow
	if focused {
		interval = extmodPollFast
	}
	if d.extmodBusy || !d.extmodLast.IsZero() && now.Sub(d.extmodLast) < interval {
		return
	}
	d.extmodLast = now
	type probe struct {
		prev    diskSnap
		tracked bool
		state   extmodState
	}
	paths := map[string]probe{}
	for _, tab := range a.allFileTabs() {
		if extmodParticipates(tab) && !d.replaceWriteBusy(tab.path) && diskBacked(d.fs, tab.path) {
			prev, tracked := d.diskSnaps[tab.path]
			paths[tab.path] = probe{prev: prev, tracked: tracked, state: d.extmodStates[tab.path]}
		}
	}
	if len(paths) == 0 {
		return
	}
	d.extmodBusy = true
	fs := d.fs
	a.bg("extmod-poll", func() func() {
		defer diag.SpanSlow("ide", "检查打开文件的磁盘状态", 100*time.Millisecond)()
		type hit struct {
			path    string
			snap    diskSnap
			deleted bool
		}
		var hits []hit
		for path, request := range paths {
			st, err := os.Stat(fs.Abs(path))
			if err != nil {
				if request.tracked && errors.Is(err, os.ErrNotExist) {
					hits = append(hits, hit{path: path, deleted: true})
				}
				continue
			}
			snap := diskSnap{mod: st.ModTime(), size: st.Size()}
			if !request.tracked || request.state == extDeleted || request.state == extOrphan ||
				!snap.mod.Equal(request.prev.mod) || snap.size != request.prev.size {
				hits = append(hits, hit{path: path, snap: snap})
			}
		}
		return func() {
			if a.ide != d || d.fs != fs {
				return
			}
			d.extmodBusy = false
			for _, result := range hits {
				tab := d.tabByPath(result.path)
				snap, tracked := d.diskSnaps[result.path]
				state := d.extmodStates[result.path]
				if !extmodParticipates(tab) || d.replaceWriteBusy(result.path) || paths[result.path] != (probe{prev: snap, tracked: tracked, state: state}) {
					continue
				}
				switch {
				case result.deleted:
					if state != extOrphan && state != extDeleted {
						a.applyExtmodDeleted(tab, a.anyDirtyForPath(result.path))
					}
				case state == extDeleted || state == extOrphan:
					a.applyExtmod(tab, result.snap, a.anyDirtyForPath(result.path))
				case !tracked:
					a.setDiskSnap(result.path, result.snap)
				case !d.extAlerted(result.path, result.snap):
					a.applyExtmod(tab, result.snap, a.anyDirtyForPath(result.path))
				}
			}
		}
	})
}

func (a *App) allFileTabs() []*ideTab {
	d := a.ide
	out := append([]*ideTab(nil), d.tabs...)
	out = append(out, d.tabs2...)
	return out
}

func (a *App) tabsForPath(p string) []*ideTab {
	var out []*ideTab
	for _, tb := range a.allFileTabs() {
		if tb != nil && tb.path == p && !tb.diff && tb.virt == "" {
			out = append(out, tb)
		}
	}
	return out
}

func (a *App) anyDirtyForPath(p string) bool {
	for _, tb := range a.tabsForPath(p) {
		if tb.buf != nil && tb.dirty() {
			return true
		}
	}
	return false
}

func (a *App) markExtmodAlerted(p string, s diskSnap) {
	a.ide.extMarkAlerted(p, s)
}

func (a *App) applyExtmod(tb *ideTab, snap diskSnap, dirty bool) {
	name := path.Base(tb.path)
	if !dirty {
		src, err := a.ide.fs.Read(tb.path)
		if err != nil {
			extmodLog.Warn("外部修改后重载失败", "path", tb.path, "err", err)
			return
		}
		text, format, err := decodeFileText(src, tb.encoding.name)
		if err != nil {
			a.ide.extSetState(tb.path, extChanged)
			a.markExtmodAlerted(tb.path, snap)
			a.toast = "磁盘内容编码已变化，请以其他编码重新打开"
			return
		}
		for _, t := range a.tabsForPath(tb.path) {
			if t.buf != nil {
				setKeepCursor(t, text)
				t.saved = normEOL(text)
				t.encoding = format
				t.draftRecovered = false
				t.eol, t.eolDisk = detectEOL(text), detectEOL(text)
				t.buf.MarkSaved()
			}
		}
		a.ide.extSetState(tb.path, extUnchanged)
		a.setDiskSnap(tb.path, snap)
		a.markExtmodAlerted(tb.path, snap)
		if path.Base(tb.path) == ".editorconfig" {
			a.ide.dropProjectRules()
		}
		a.toast = "已从磁盘重新载入 " + name
		extmodLog.Info("外部修改自动重载", "path", tb.path)
		return
	}
	a.ide.extSetState(tb.path, extChanged)
	a.setDiskSnap(tb.path, snap)
	a.markExtmodAlerted(tb.path, snap)
	extmodLog.Warn("外部修改与本地未保存冲突", "path", tb.path)
}

func (a *App) applyExtmodDeleted(tb *ideTab, dirty bool) {
	a.ide.extSetState(tb.path, extDeleted)
	a.markExtmodAlerted(tb.path, diskSnap{})
	extmodLog.Warn("磁盘文件已删除", "path", tb.path, "dirty", dirty)
}

// reloadTabFromDisk 丢弃缓冲区,读回磁盘(用户点「重新载入」或调试)。
func (a *App) reloadTabFromDisk(tb *ideTab, user bool) {
	if tb == nil || tb.buf == nil {
		return
	}
	src, err := a.ide.fs.Read(tb.path)
	if err != nil {
		a.toast = "重新载入失败:" + err.Error()
		return
	}
	text, format, err := decodeFileText(src, tb.encoding.name)
	if err != nil {
		a.toast = "重新载入失败，请选择正确的编码"
		return
	}
	for _, t := range a.tabsForPath(tb.path) {
		if t.buf == nil {
			continue
		}
		setKeepCursor(t, text)
		t.saved = normEOL(text)
		t.eol, t.eolDisk = detectEOL(text), detectEOL(text)
		t.encoding, t.draftRecovered = format, false
		t.buf.MarkSaved()
	}
	a.ide.extSetState(tb.path, extUnchanged)
	a.recordDiskSnap(tb)
	a.ide.invalidate()
	if path.Base(tb.path) == ".editorconfig" {
		a.ide.dropProjectRules()
	}
	if user {
		name := path.Base(tb.path)
		a.toast = "已从磁盘重新载入 " + name
	}
	extmodLog.Info("用户重新载入", "path", tb.path)
}

func (a *App) keepMineExtmod(tb *ideTab) {
	if tb == nil {
		return
	}
	a.ide.extSetState(tb.path, extKeep)
	a.recordDiskSnap(tb)
	extmodLog.Info("保留本地版本", "path", tb.path)
}

func (a *App) keepOrphanExtmod(tb *ideTab) {
	if tb == nil {
		return
	}
	a.ide.extSetState(tb.path, extOrphan)
	delete(a.ide.extmodAlert, tb.path)
	extmodLog.Info("删除后保留在编辑器", "path", tb.path)
}

func (a *App) openExtmodDiff(tb *ideTab) {
	if tb == nil || tb.buf == nil {
		return
	}
	disk, err := a.ide.fs.Read(tb.path)
	if err != nil {
		disk = ""
	} else if decoded, _, decodeErr := decodeFileText(disk, tb.encoding.name); decodeErr == nil {
		disk = decoded
	}
	buf := tb.buf.String()
	id := "diff:extmod:" + tb.path
	if t := a.ide.tab(id); t != nil {
		a.ide.active, a.ide.sel = id, tb.path
		return
	}
	a.ide.addDiffTab(id, tb.path, "磁盘 ↔ 编辑器", disk, buf, true)
	if t := a.ide.tab(id); t != nil && t.dv != nil {
		t.dv.Editable = false
	}
	a.ide.active = id
	extmodLog.Info("打开外部修改差异", "path", tb.path)
}

// extmodBanner 磁盘变化时在编辑器顶部显示(修改冲突或文件已删除)。
func (a *App) extmodBanner(c *ui.Context, tb *ideTab) {
	if tb == nil {
		return
	}
	t := a.tk
	name := path.Base(tb.path)
	state := a.ide.extmodStates[tb.path]
	if state == extDeleted {
		ui.Row(c).Shrink(0).Gap(8).Padding(6, 12).Background(t.ErrSoft).BorderWidth(0, 0, 1, 0).BorderColor(t.Err).
			AlignItems(ui.Center).FontSize(theme.FsCap).Children(func() {
			kit.Ic(c, "errc", kit.S12).TextColor(t.Err)
			ui.Text(c, name+" 已在磁盘上被删除").TextColor(t.Err).Grow(1)
			kit.Btn(c, "保留在编辑器", kit.BtnOpt{Small: true}).OnClick(func() { a.keepOrphanExtmod(tb) })
			kit.Btn(c, "关闭标签", kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(func() { a.closeExtmodTabs(tb.path) })
		})
		return
	}
	if state != extChanged {
		if tb.draftRecovered {
			message := "已恢复未保存草稿。保存后写入磁盘。"
			if tb.isUntitled() {
				message = "已恢复未命名草稿。首次保存时请选择文件位置。"
			}
			ui.Text(c, message).TextColor(t.Tx2).FontSize(theme.FsCap).
				Padding(6, 12).Background(t.WarnSoft).Shrink(0)
		}
		return
	}
	ui.Row(c).Shrink(0).Gap(8).Padding(6, 12).Background(t.WarnSoft).BorderWidth(0, 0, 1, 0).BorderColor(t.Warn).
		AlignItems(ui.Center).FontSize(theme.FsCap).Children(func() {
		kit.Ic(c, "alert", kit.S12).TextColor(t.Warn)
		message := "磁盘上的 " + name + " 已有新版本"
		if tb.draftRecovered {
			message = "已恢复草稿。磁盘上的文件已被修改。"
		}
		ui.Text(c, message).TextColor(t.Warn).Grow(1)
		kit.Btn(c, "重新载入", kit.BtnOpt{Small: true}).OnClick(func() { a.reloadTabFromDisk(tb, true) })
		kit.Btn(c, "保留我的", kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(func() { a.keepMineExtmod(tb) })
		kit.Btn(c, "查看差异", kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(func() { a.openExtmodDiff(tb) })
	})
}

func (a *App) closeExtmodTabs(p string) {
	a.closeTabsWhere(func(tab *ideTab) bool { return tab.path != p || tab.diff || tab.virt != "" })
	extmodLog.Info("请求关闭已删除文件的标签", "path", p)
}

// extmodSaveIntercept 在 ⌘S / 保存命令前调用;需要确认时弹框并返回 true(中止同步保存)。
func (a *App) extmodSaveIntercept() bool {
	d := a.ide
	tb := d.cur()
	if tb == nil || tb.diff || tb.virt != "" || tb.buf == nil {
		return false
	}
	state := d.extmodStates[tb.path]
	if state == extUnchanged {
		return false
	}
	fs := d.fs
	save := func() {
		if a.ide != d || d.fs != fs || !slices.Contains(d.tabs, tb) && !slices.Contains(d.tabs2, tb) {
			return
		}
		if err := d.saveTab(tb); err != nil {
			a.toast = "保存失败：" + err.Error()
			extmodLog.Warn("保存外部修改的文件失败", "path", tb.path, "err", err)
		}
	}
	name := path.Base(tb.path)
	if state == extDeleted || state == extOrphan {
		a.confirmDlg("保存 "+name+"？", "文件已在磁盘上被删除，保存将按当前路径重新创建该文件。", "保存", false, save)
	} else {
		a.confirmDlg("用编辑器里的内容覆盖磁盘上的 "+name+"？", "保存会替换磁盘上的版本。", "覆盖保存", false, save)
	}
	return true
}

// dbgExtmod 演示 / 截图: -ed extmod:dirty|clean|deleted|auto|overwrite|recreate
func (a *App) dbgExtmod(arg string) {
	tb := a.ide.cur()
	if tb == nil || tb.buf == nil {
		a.ide.openFile("src/router.rs", true)
		tb = a.ide.cur()
	}
	if tb == nil {
		return
	}
	switch arg {
	case "auto", "clean":
		if diskBacked(a.ide.fs, tb.path) {
			a.recordDiskSnap(tb)
			_ = a.ide.fs.Write(tb.path, tb.saved+"\n// extmod demo\n")
			a.ide.extmodLast = time.Time{}
			a.extmodTick()
			return
		}
		fallthrough
	case "dirty":
		for _, t := range a.tabsForPath(tb.path) {
			if t.buf != nil && t.saved == t.buf.String() {
				t.buf.Set(t.buf.String() + "\n// local edit")
			}
		}
		a.ide.extSetState(tb.path, extChanged)
		a.markExtmodAlerted(tb.path, diskSnap{mod: time.Now(), size: 1})
	case "deleted":
		a.ide.extSetState(tb.path, extDeleted)
	case "overwrite":
		a.ide.extSetState(tb.path, extKeep)
		a.extmodSaveIntercept()
	case "recreate":
		a.ide.extSetState(tb.path, extOrphan)
		a.extmodSaveIntercept()
	default:
		a.ide.extSetState(tb.path, extChanged)
	}
}
