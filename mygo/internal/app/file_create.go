package app

import (
	"errors"
	"os"
	"path"
	"time"

	"gode/internal/diag"
	"gode/internal/workspace"
)

type treeCreation struct {
	target string
	folder bool
}

type createdListing struct {
	dir     string
	entries []workspace.Entry
	err     error
}

func (a *App) createTreeEntry(mutable workspace.Mutable, name string) {
	if a.fo.creating() {
		return
	}
	if a.fo.locate != nil {
		a.fo.err = "尚未创建，请确认创建位置后再按 Enter"
		return
	}
	if err := workspace.ValidPath(name); err != nil {
		a.fo.err, a.fo.focus = opErrText(err, name), true
		return
	}
	model, base := a.ide, a.fo.dir
	fs := model.fs
	job := &treeCreation{target: path.Join(base, name), folder: a.fo.kind == "newdir"}
	a.fo.create, a.fo.focus, a.fo.err = job, false, ""
	a.bg("新建文件树条目", func() func() {
		defer diag.SpanSlow("ide", "新建文件树条目", 150*time.Millisecond, "path", job.target)()
		err := workspace.CreateIn(mutable, base, name, job.folder)
		var listings []createdListing
		var snap *diskSnap
		if err == nil {
			if !job.folder && viewerKind(job.target) == "" && diskBacked(fs, job.target) {
				snap = &diskSnap{}
				if info, statErr := os.Stat(fs.Abs(job.target)); statErr == nil {
					snap.mod = info.ModTime()
				}
			}
			dir := parentDir(job.target)
			if job.folder {
				dir = job.target
			}
			for ; ; dir = parentDir(dir) {
				entries, listErr := fs.List(dir)
				listings = append(listings, createdListing{dir: dir, entries: entries, err: listErr})
				if listErr != nil {
					uxLog.Warn("新建后列目录失败", "dir", dir, "err", listErr)
				}
				if dir == base || dir == "" {
					break
				}
			}
			uxLog.Info("新建", "path", job.target, "dir", job.folder)
		} else {
			uxLog.Warn("新建失败", "path", job.target, "err", err)
		}
		return func() {
			if a.ide != model || model.fs != fs || a.fo.create != job {
				return
			}
			if err != nil {
				a.fo.create, a.fo.focus, a.fo.err = nil, true, opErrText(err, name)
				if errors.Is(err, os.ErrNotExist) {
					model.dropLists()
					a.fo.locate = &treeCreateTarget{path: base}
					a.fo.err = "原创建位置已失效，请确认位置后重试"
				}
				return
			}
			a.fo = fileOp{}
			for _, listing := range listings {
				if read := model.listPend[listing.dir]; read != nil {
					read.obsolete = true
				}
				if listing.err != nil {
					delete(model.listCache, listing.dir)
					continue
				}
				model.cacheListing(listing.dir, listing.entries)
			}
			model.treeLineBuf, model.rootShut = nil, false
			for parent := parentDir(job.target); parent != ""; parent = parentDir(parent) {
				model.open[parent] = true
			}
			if job.folder {
				model.open[job.target] = true
			} else {
				model.dropFileCatalog()
				model.textCacheBytes -= len(model.textCache[job.target])
				delete(model.textCache, job.target)
				delete(model.symCache, job.target)
				if path.Base(job.target) == ".editorconfig" {
					model.dropProjectRules()
				}
				a.openCreatedFile(job.target, snap)
				a.sc.last = time.Time{}
			}
			model.sel, model.revealTo = job.target, job.target
			a.toast = "已新建 " + job.target
		}
	})
}

func (a *App) openCreatedFile(target string, snap *diskSnap) {
	model := a.ide
	pane := model.paneSel
	tab := model.tabOn(target, model.paneTabs(pane))
	if tab == nil && model.splitDir != 0 {
		if other := model.tabOn(target, model.paneTabs(1-pane)); other != nil {
			tab, pane = other, 1-pane
		}
	}
	if tab == nil {
		tab = &ideTab{id: target, path: target}
		model.initCreatedFile(tab)
		model.extSetState(target, extUnchanged)
		model.addTab(tab)
	} else {
		model.reveal()
		tab.preview, model.paneSel, *model.paneActive(pane) = false, pane, tab.id
		if a.anyDirtyForPath(target) {
			model.extSetState(target, extChanged)
		} else {
			model.syncSavedFile(target, "")
			for _, existing := range a.tabsForPath(target) {
				model.detachTextLoad(existing)
				existing.restoring, existing.draftRecovered = false, false
				if existing.buf == nil {
					existing.cancelLargeRead()
					existing.large, existing.err, existing.tooLarge = nil, "", false
					model.initCreatedFile(existing)
				} else {
					existing.encoding = fileEncoding{name: utf8Encoding}
				}
			}
			model.extSetState(target, extUnchanged)
		}
	}
	if snap != nil {
		a.setDiskSnap(target, *snap)
	}
	if tab.buf != nil {
		model.cz.zone, a.filesFocus, a.focusEditor = zoneEditor, false, tab
	}
}

func (model *ide) initCreatedFile(tab *ideTab) {
	if viewer := viewerKind(tab.path); viewer != "" {
		tab.viewer, tab.vw = viewer, &viewerState{}
	} else {
		tab.viewer, tab.vw = "", nil
		model.initFileText(tab, "", fileEncoding{name: utf8Encoding})
	}
}
