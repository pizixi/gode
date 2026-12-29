package app

import (
	"errors"
	"os"
	"strings"
	"time"

	"gode/internal/diag"
	"gode/internal/workspace"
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

func writeCheckedText(fs workspace.FS, path, written, base, diskEOL string, format fileEncoding) (extmodState, error) {
	disk, err := fs.Read(path)
	if err == nil {
		text, encoding, decodeErr := decodeFileText(disk, format.name)
		if decodeErr != nil || encoding.label() != format.label() || encoding.bom != format.bom {
			return extChanged, errors.New("磁盘编码已变化，请取消后比较差异")
		}
		if normEOL(text) != base || detectEOL(text) != diskEOL {
			return extChanged, errors.New("磁盘内容已变化，请取消后比较差异")
		}
		err = workspace.WriteAfterRead(fs, path, disk, written)
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		return extDeleted, err
	case errors.Is(err, workspace.ErrFileChanged):
		return extChanged, err
	}
	return extUnchanged, err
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
			a.toast = "保存失败：" + saveErrorText(err)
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
	if d.renameUndo[path].matches(buffer) {
		source = "重命名前"
	}
	return func() func() {
		defer diag.SpanSlow("ide", "保存文件", 100*time.Millisecond, "path", path)()
		text := snapshot.String()
		saved := rules.apply(path, text)
		written, err := format.encode(withEOL(saved, eol))
		state := extUnchanged
		if err == nil {
			if overwrite {
				err = fs.Write(path, written)
			} else {
				state, err = writeCheckedText(fs, path, written, base, diskEOL, format)
			}
		}
		var snap diskSnap
		if err == nil {
			if saved != base && !overwrite {
				history.record(fs.Abs(path), source, base)
			}
			if info, statErr := os.Stat(fs.Abs(path)); statErr == nil {
				snap = diskSnap{mod: info.ModTime(), size: info.Size()}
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
					a.saveFailed(path, saveErrorText(err))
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
					a.pd.err = path + " 保存失败：" + saveErrorText(err)
					return
				}
				a.saveNextBeforeLeaving(job.leave)
			} else if err == nil && job.again && target != nil && target.buf == buffer && target.dirty() {
				a.saveText(target, false)
			}
		}
	}
}

const (
	saveBusy   = "其他程序正在占用文件，请解除占用后重试。"
	saveDenied = "没有写入权限，请检查文件和所在文件夹的权限。"
)

func saveErrorText(err error) string {
	switch {
	case workspace.IsFileBusy(err):
		return saveBusy
	case errors.Is(err, os.ErrPermission):
		return saveDenied
	}
	// 完整路径和系统操作留在诊断日志里，通知直接显示失败原因。
	switch cause := err.(type) {
	case *os.LinkError:
		return cause.Err.Error()
	case *os.PathError:
		return cause.Err.Error()
	}
	return err.Error()
}

func (a *App) saveFailed(path, message string) {
	fs := a.ide.fs
	a.noticeWarn("保存失败 · "+baseName(path), message, []noticeAction{{label: "重试", run: func() {
		if a.ide.fs == fs && a.ide.focusFile(path, true) != nil {
			a.saveCurrent()
		}
	}}})
}
