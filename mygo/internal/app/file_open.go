package app

import (
	"context"
	"os"
	"time"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/workspace"
)

// 只判断文件是否存在，避免在打开前或鼠标经过链接时读取整份磁盘文件。
func isWorkspaceFile(fs workspace.FS, path string) bool {
	if diskBacked(fs, path) {
		info, err := os.Stat(fs.Abs(path))
		return err == nil && info.Mode().IsRegular()
	}
	_, err := fs.Read(path)
	return err == nil
}

type textLoadTask struct{ cancel context.CancelFunc }

func (model *ide) detachTextLoad(tab *ideTab) {
	task := tab.textLoad
	if task == nil {
		return
	}
	tab.textLoad = nil
	for _, group := range [][]*ideTab{model.tabs, model.tabs2} {
		for _, other := range group {
			if other.textLoad == task {
				return
			}
		}
	}
	task.cancel()
}

func (a *App) openPickedFile(filename string, pin bool) *ideTab {
	model := a.ide
	filename = model.filePath(filename)
	if existing := model.focusFile(filename, pin); existing != nil {
		return existing
	}
	if !diskBacked(model.fs, filename) || viewerKind(filename) != "" {
		model.openFile(filename, pin)
		return model.cur()
	}
	tab := &ideTab{id: filename, path: filename, preview: !pin}
	model.addTab(tab)
	a.startTextOpen(tab)
	return tab
}

func (a *App) startTextOpen(tab *ideTab) {
	if work := a.prepareTextOpen(tab); work != nil {
		ideLog.Info("打开文本文件", "path", tab.path)
		a.bg("打开文本文件", work)
	}
}

func (a *App) prepareTextOpen(tab *ideTab) func() func() {
	model, fs, filename := a.ide, a.ide.fs, tab.path
	if tab.textLoad != nil || tab.buf != nil {
		return nil
	}
	tab.err, tab.encodingIssue = "", false
	for _, other := range a.tabsForPath(filename) {
		if other.textLoad != nil {
			tab.textLoad = other.textLoad
			return nil
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	task := &textLoadTask{cancel: cancel}
	tab.textLoad = task
	if a.textReadSlots == nil {
		a.textReadSlots = make(chan struct{}, 2)
	}
	slots := a.textReadSlots
	encoding, language := tab.encoding, tab.langPick
	return func() func() {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-ctx.Done():
			return nil
		}
		if ctx.Err() != nil {
			return nil
		}
		defer diag.SpanSlow("ide", "读取并解码文件", 100*time.Millisecond)()
		var snap diskSnap
		if diskBacked(fs, filename) {
			if info, err := os.Stat(fs.Abs(filename)); err == nil {
				snap = diskSnap{mod: info.ModTime(), size: info.Size()}
			}
		}
		loaded := &ideTab{path: filename, encoding: encoding, langPick: language}
		loader := ide{fs: fs}
		loader.loadText(ctx, loaded)
		if ctx.Err() != nil {
			return nil
		}
		return func() {
			defer cancel()
			if ctx.Err() != nil || a.ide != model || model.fs != fs {
				return
			}
			for _, target := range a.tabsForPath(filename) {
				if target.textLoad != task {
					continue
				}
				target.textLoad = nil
				target.err, target.encodingIssue = loaded.err, loaded.encodingIssue
				if loaded.buf == nil {
					continue
				}
				target.buf, target.encoding, target.saved, target.dirtyM = loaded.buf, loaded.encoding, loaded.saved, loaded.dirtyM
				target.eol, target.eolDisk = loaded.eol, loaded.eolDisk
				if loaded.st != nil {
					target.st, loaded.st = loaded.st, nil
				} else {
					target.st = &editor.State{Buffer: target.buf}
				}
				target.st.ReadOnly = target.diskRO
				model.restoreFolds(target)
				target.resolvePendingJump()
				if model.extmodStates[filename] != extUnchanged && !a.anyDirtyForPath(filename) {
					model.extSetState(filename, extUnchanged)
				}
				if !snap.mod.IsZero() {
					a.setDiskSnap(filename, snap)
				}
			}
		}
	}
}
