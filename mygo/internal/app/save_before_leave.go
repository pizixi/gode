package app

import (
	"errors"
	"os"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/theme"
)

type leaveSave struct {
	tabs    []*ideTab
	list    ui.ListState
	next    int
	running bool
	label   string
	resume  func()
	demoEnd time.Time
}

// confirmLeaving 只询问最后一处即将关闭的编辑缓冲区。
func (a *App) confirmLeaving(action, verb string, closing []*ideTab, resume func()) {
	if a.pd.leave != nil && a.pd.leave.running {
		return
	}
	if slices.ContainsFunc(closing, (*ideTab).savingUntitled) {
		a.toast = "正在保存未命名文件，请稍候"
		return
	}
	if !slices.ContainsFunc(closing, (*ideTab).hasEdits) {
		resume()
		return
	}
	closed := make(map[*ideTab]bool, len(closing))
	for _, tab := range closing {
		closed[tab] = true
	}
	retained := make(map[*editor.Buffer]bool)
	for _, tab := range a.allFileTabs() {
		if !closed[tab] {
			retained[tab.editBuffer()] = true
		}
	}
	var edits []*ideTab
	for _, tab := range closing {
		if buf := tab.editBuffer(); buf != nil && !retained[buf] && tab.hasEdits() {
			retained[buf] = true
			edits = append(edits, tab)
		}
	}
	if len(edits) == 0 {
		resume()
		return
	}
	a.confirmDlg(action+"前保存修改？", "以下 "+itoa(len(edits))+" 个标签有未保存的修改。", "不保存并"+verb, true, resume)
	a.pd.leave = &leaveSave{tabs: edits, label: "保存并" + verb, resume: resume}
}

func (a *App) leaveSaveList(c *ui.Context, save *leaveSave) {
	t := a.tk
	if !save.demoEnd.IsZero() {
		if wait := time.Until(save.demoEnd); wait > 0 {
			c.After(wait)
		} else {
			save.running, save.demoEnd = false, time.Time{}
		}
	}
	ui.List(c, &save.list, len(save.tabs), func(i int) {
		tab := save.tabs[i]
		name := tab.path
		if tab.isUntitled() {
			name = tab.title()
		}
		ui.Row(c).Height(theme.Px(24)).AlignItems(ui.Center).PaddingX(8).Children(func() {
			ui.Text(c, name).SingleLine().MinWidth(0).TextColor(t.Tx2).Tooltip(name)
		})
	}).Height(theme.Px(float32(min(6, len(save.tabs)) * 24))).Background(t.Fill1).Radius(t.RSm())
	if save.running {
		ui.Text(c, "正在保存 "+itoa(save.next+1)+" / "+itoa(len(save.tabs))+"…").TextColor(t.Tx3)
	} else if a.pd.err != "" {
		ui.Text(c, a.pd.err).TextColor(t.Err).LineHeight(theme.LhBody)
	}
}

func (a *App) saveBeforeLeaving(save *leaveSave) {
	save.next, save.running, a.pd.err = 0, true, ""
	a.saveNextBeforeLeaving(save)
}

func (a *App) saveNextBeforeLeaving(save *leaveSave) {
	for save.next < len(save.tabs) && !save.tabs[save.next].hasEdits() {
		save.next++
	}
	if save.next == len(save.tabs) {
		a.closeProjDlg()
		save.resume()
		return
	}
	tab := save.tabs[save.next]
	d := a.ide
	buf := tab.editBuffer()
	name := tab.path
	if tab.isUntitled() {
		name = tab.title()
	}
	fail := func(err error) {
		save.running = false
		a.pd.err = name + " 保存失败：" + err.Error()
		ideLog.Warn("离开前保存失败", "文件", name, "err", err)
	}
	if tab.isUntitled() {
		a.saveUntitled(tab, func(saved bool, err error) {
			if a.pd.leave != save {
				return
			}
			if err != nil {
				fail(err)
			} else if !saved {
				save.running = false
			} else if tab.hasEdits() {
				fail(errors.New("保存期间内容有变化，请重试"))
			} else {
				save.next++
				a.saveNextBeforeLeaving(save)
			}
		})
		return
	}
	if tab.diskRO {
		fail(errors.New("文件为只读"))
		return
	}
	if d.diffSave != nil && d.diffSave.path == tab.path {
		fail(errors.New("差异正在保存，请稍后重试"))
		return
	}
	if d.replaceWriteBusy(tab.path) {
		fail(errReplacingFile)
		return
	}
	for _, other := range a.allFileTabs() {
		if other.path == tab.path && other.editBuffer() != buf && other.hasEdits() {
			fail(errors.New("同一文件有两份未保存的修改，请分别处理"))
			return
		}
	}
	if d.beforeSave != nil && !tab.diff {
		d.beforeSave(tab)
	}
	p, text, version := tab.path, buf.String(), buf.Version()
	base, diskEOL, eol := tab.saved, tab.eolSaved(), tab.targetEOL()
	format, diff := tab.encoding, tab.diff
	diffBase, diffMissing := tab.dvNew, tab.diffWorkMissing
	if diff {
		eol = detectEOL(diffBase)
	}
	fs := d.fs
	a.bg("离开前保存", func() func() {
		end := diag.SpanSlow("ide", "离开前保存", sessionCheck, "path", p)
		defer end()
		disk, err := fs.Read(p)
		if diff {
			err = validateDiffVersion(disk, err, diffBase, diffMissing)
		} else if err == nil {
			var versionFormat fileEncoding
			disk, versionFormat, err = decodeFileText(disk, format.name)
			if err == nil && versionFormat.label() != format.label() {
				err = errors.New("磁盘编码已变化，请取消后比较差异")
			}
			if err == nil && (normEOL(disk) != base || detectEOL(disk) != diskEOL) {
				err = errors.New("磁盘内容已变化，请取消后比较差异")
			}
		}
		var written string
		if err == nil {
			written, err = format.encode(withEOL(text, eol))
		}
		var snap diskSnap
		if err == nil {
			err = fs.Write(p, written)
			if err == nil && diskBacked(fs, p) {
				if info, statErr := os.Stat(fs.Abs(p)); statErr == nil {
					snap = diskSnap{mod: info.ModTime(), size: info.Size()}
				}
			}
		}
		return func() {
			if a.ide != d || a.pd.leave != save {
				return
			}
			if d.fs != fs {
				fail(errors.New("项目已切换"))
				return
			}
			if err != nil {
				fail(err)
				return
			}
			if !snap.mod.IsZero() {
				a.setDiskSnap(p, snap)
			}
			if diff {
				d.finishDiffSave(tab, written, version)
			} else {
				d.finishTextSave(tab, text, eol, version, false)
			}
			if tab.hasEdits() {
				fail(errors.New("保存期间内容有变化，请重试"))
				return
			}
			save.next++
			a.saveNextBeforeLeaving(save)
		}
	})
}
