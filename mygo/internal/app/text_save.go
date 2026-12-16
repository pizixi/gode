package app

import (
	"errors"
	"os"
	"strings"
	"time"

	"gode/internal/diag"
)

type textSave struct {
	again bool
	leave *leaveSave
}

func (d *ide) savingUnder(path string) bool {
	for name := range d.textSaves {
		if name == path || strings.HasPrefix(name, path+"/") {
			return true
		}
	}
	return false
}

func (d *ide) checkTextSave(t *ideTab) error {
	switch {
	case t.isUntitled():
		return errors.New("未命名文件需先选择保存位置")
	case d.diffSave != nil && d.diffSave.path == t.path:
		return errors.New("差异正在保存，请稍后重试")
	case d.replaceWriteBusy(t.path):
		return errReplacingFile
	case t.encodingBusy:
		return errors.New("正在按编码打开，请稍后保存")
	case t.diskRO:
		return errors.New("只读文件不能保存")
	}
	return nil
}

func checkDiskText(disk, base, diskEOL string, format fileEncoding) error {
	text, encoding, err := decodeFileText(disk, format.name)
	if err != nil || encoding.label() != format.label() || encoding.bom != format.bom {
		return errors.New("磁盘编码已变化，请取消后比较差异")
	}
	if normEOL(text) != base || detectEOL(text) != diskEOL {
		return errors.New("磁盘内容已变化，请取消后比较差异")
	}
	return nil
}

func (a *App) saveText(tab *ideTab, overwrite bool) {
	if tab == nil || tab.buf == nil || tab.diff {
		return
	}
	d := a.ide
	if job := d.textSaves[tab.path]; job != nil {
		job.again = true
		return
	}
	if err := d.checkTextSave(tab); err != nil {
		a.toast = err.Error()
		return
	}
	if !diskBacked(d.fs, tab.path) {
		if err := d.saveTab(tab); err != nil {
			a.toast = "保存失败：" + err.Error()
		}
		return
	}
	a.bg("保存文本文件", a.prepareTextSave(tab, overwrite))
}

// 主线程只取快照与规则。保存中输入的新版本继续作为草稿，后台结果仅更新已写入的基线。
func (a *App) prepareTextSave(tab *ideTab, overwrite bool) func() func() {
	d, fs, path, buffer := a.ide, a.ide.fs, tab.path, tab.buf
	job := &textSave{}
	if d.textSaves == nil {
		d.textSaves = make(map[string]*textSave)
	}
	d.textSaves[path] = job
	tab.keepEditedPreview()
	a.ensureProjectRules(tab)
	rules := a.rulesForSave(tab, path)
	snapshot, format, eol := buffer.Snapshot(), tab.encoding, tab.targetEOL()
	base, diskEOL := tab.saved, tab.eolSaved()
	history := a.historyWriter()
	source := "保存前"
	if version, ok := d.renameUndo[path]; ok && version == snapshot.Version() {
		source = "重命名前"
	}
	return func() func() {
		defer diag.SpanSlow("ide", "保存文件", 100*time.Millisecond, "path", path)()
		text := snapshot.String()
		saved := rules.apply(path, text)
		written, err := format.encode(withEOL(saved, eol))
		state := extUnchanged
		if err == nil && !overwrite {
			var disk string
			disk, err = fs.Read(path)
			if errors.Is(err, os.ErrNotExist) {
				state = extDeleted
			} else if err == nil {
				err = checkDiskText(disk, base, diskEOL, format)
				if err != nil {
					state = extChanged
				}
			}
		}
		var snap diskSnap
		if err == nil {
			err = fs.Write(path, written)
			if err == nil {
				if saved != base && !overwrite {
					history.record(fs.Abs(path), source, base)
				}
				if info, statErr := os.Stat(fs.Abs(path)); statErr == nil {
					snap = diskSnap{mod: info.ModTime(), size: info.Size()}
				}
			}
		}
		return func() {
			if a.ide != d || d.fs != fs || d.textSaves[path] != job {
				return
			}
			delete(d.textSaves, path)
			target := d.tab(path)
			if target != nil && target.buf == buffer {
				if err != nil {
					if state != extUnchanged {
						d.extSetState(path, state)
					}
					ideLog.Warn("保存失败", "path", path, "err", err)
					a.saveFailed(path, err)
				} else {
					version := snapshot.Version()
					if buffer.Version() == version && saved != text {
						setKeepCursor(target, saved)
						version = buffer.Version()
					}
					if !snap.mod.IsZero() {
						a.setDiskSnap(path, snap)
					}
					d.finishTextSave(target, saved, eol, version, false)
				}
			}
			if job.leave != nil && a.pd.leave == job.leave {
				if err != nil {
					job.leave.running = false
					a.pd.err = err.Error()
					return
				}
				a.saveNextBeforeLeaving(job.leave)
			} else if err == nil && job.again && target != nil && target.buf == buffer && target.dirty() {
				a.saveText(target, false)
			}
		}
	}
}

func (a *App) saveFailed(path string, err error) {
	fs := a.ide.fs
	a.noticeWarn("保存失败", path+" · "+err.Error(), []noticeAction{{label: "重试", run: func() {
		if a.ide.fs == fs && a.ide.focusFile(path, true) != nil {
			a.saveCurrent()
		}
	}}})
}
