package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/demo"
	"gode/internal/diag"
	"gode/internal/theme"
	"gode/internal/workspace"
)

type untitledState struct {
	number          int
	name            string
	saving          bool
	err             string
	demoEnd         time.Time
	snapshotText    string
	snapshotVersion uint64
}

func (tab *ideTab) isUntitled() bool { return tab != nil && tab.untitled != nil }

func (tab *ideTab) savingUntitled() bool { return tab.isUntitled() && tab.untitled.saving }

func untitledID(number int) string { return "\x00untitled:" + itoa(number) }

func (d *ide) untitledTab(number int) *ideTab {
	d.untitledSeq = max(d.untitledSeq, number)
	return &ideTab{id: untitledID(number), untitled: &untitledState{number: number, name: "Untitled-" + itoa(number)}}
}

func (a *App) newUntitled(pane int8) *ideTab {
	d := a.ide
	if d.splitDir == 0 {
		pane = 0
	}
	tab := d.untitledTab(d.untitledSeq + 1)
	d.initFileText(tab, "", fileEncoding{})
	d.paneSel = pane
	d.addTabTo(pane, tab)
	d.cz.zone, a.filesFocus = zoneEditor, false
	a.focusEditor = tab
	ideLog.Info("新建未命名文件", "name", tab.title(), "组", pane)
	return tab
}

func untitledSavePath(fs workspace.FS, picked string) string {
	switch base := workspace.Unwrap(fs).(type) {
	case *workspace.OS:
		if rel, ok := relUnder(base.Abs(""), picked); ok && rel != "" {
			return rel
		}
	case *workspace.Multi:
		for _, root := range base.Roots() {
			if rel, ok := relUnder(root.FS.Abs(""), picked); ok && rel != "" {
				return root.Name + "/" + rel
			}
		}
	}
	return filepath.ToSlash(picked)
}

func (a *App) saveUntitled(tab *ideTab, done func(saved bool, err error)) {
	if !tab.isUntitled() || a.ide.tab(tab.id) != tab {
		if done != nil {
			done(false, nil)
		}
		return
	}
	if slices.ContainsFunc(a.allFileTabs(), (*ideTab).savingUntitled) {
		a.toast = "正在保存未命名文件，请稍候"
		if done != nil {
			done(false, nil)
		}
		return
	}
	d, draft := a.ide, tab.untitled
	fs := d.fs
	draft.saving, draft.err = true, ""
	finish := func(saved bool, err error) {
		draft.saving = false
		if err != nil {
			draft.err = "保存失败：" + err.Error()
			ideLog.Warn("保存未命名文件失败", "name", draft.name, "err", err)
		}
		if done != nil {
			done(saved, err)
		}
	}
	current := func() bool { return a.ide == d && d.fs == fs && d.tab(tab.id) == tab && tab.untitled == draft }
	write := func(dest string) {
		a.writeUntitled(tab, fs, dest, current, finish)
	}
	if fs == nil {
		finish(false, errors.New("没有可用的文件系统"))
		return
	}
	if a.runDemo {
		if _, memory := workspace.Unwrap(fs).(*workspace.Mem); !memory {
			finish(false, errors.New("演示模式只允许保存到沙盒"))
			return
		}
		write(draft.name + ".txt")
		return
	}
	if a.win == nil {
		finish(false, errors.New("没有窗口可选择保存位置"))
		return
	}
	defaultPath := draft.name
	if a.proj != "" {
		defaultPath = filepath.Join(a.proj, defaultPath)
	}
	opts := mygo.SaveDialogOptions{Parent: a.win, Title: "保存 " + draft.name, DefaultPath: defaultPath, CreateDirectories: true}
	a.bg("选择未命名文件保存位置", func() func() {
		defer diag.SpanSlow("ide", "选择未命名文件保存位置", 300*time.Millisecond)()
		picked, err := mygo.Dialog.Save(opts)
		var dest string
		if err == nil && picked != "" {
			if !filepath.IsAbs(picked) {
				err = errors.New("保存位置不是绝对路径")
			} else {
				dest = untitledSavePath(fs, filepath.Clean(picked))
			}
		}
		return func() {
			if err != nil || dest == "" || !current() {
				finish(false, err)
				return
			}
			write(dest)
		}
	})
}

func (a *App) writeUntitled(tab *ideTab, fs workspace.FS, dest string, current func() bool, finish func(bool, error)) {
	for _, open := range a.allFileTabs() {
		if open.path == dest && (!open.diff || open.hasEdits()) {
			finish(false, errors.New("目标文件已在编辑器中打开，请选择其他位置"))
			return
		}
	}
	text, version, eol, encoding := tab.buf.String(), tab.buf.Version(), tab.targetEOL(), tab.encoding
	rules := a.rulesForSave(tab, dest)
	a.bg("写入未命名文件", func() func() {
		defer diag.SpanSlow("ide", "写入未命名文件", 100*time.Millisecond, "path", dest)()
		saved := rules.apply(dest, text)
		written, err := encoding.encode(withEOL(saved, eol))
		if err == nil {
			err = fs.Write(dest, written)
		}
		var snap diskSnap
		if err == nil && diskBacked(fs, dest) {
			if info, statErr := os.Stat(fs.Abs(dest)); statErr == nil {
				snap = diskSnap{mod: info.ModTime(), size: info.Size()}
			}
		}
		return func() {
			if !current() {
				finish(false, nil)
				return
			}
			if err != nil {
				finish(false, err)
				return
			}
			if saved != text && tab.buf.Version() == version {
				setKeepCursor(tab, saved)
				version = tab.buf.Version()
			}
			a.finishUntitledSave(tab, dest, saved, eol, version, snap)
			finish(true, nil)
		}
	})
}

func (a *App) finishUntitledSave(tab *ideTab, dest, text, eol string, version uint64, snap diskSnap) {
	d, oldID := a.ide, tab.id
	tab.id, tab.path, tab.untitled = dest, dest, nil
	for _, active := range []*string{&d.active, &d.active2} {
		if *active == oldID {
			*active = dest
		}
	}
	delete(d.tabW, oldID)
	if tab.langPick == "" {
		tab.buf.SetLanguage(langForFile(dest, text))
	}
	if isMarkdownFile(dest) {
		tab.mdMode = mdSource
	}
	if d.cur() == tab {
		d.sel, a.focusEditor = dest, tab
	}
	if !snap.mod.IsZero() {
		a.setDiskSnap(dest, snap)
	}
	d.finishTextSave(tab, text, eol, version, false)
	if !workspace.IsExternalPath(dest) {
		a.afterFileChange()
	}
}

func (a *App) untitledBanner(c *ui.Context, tab *ideTab) {
	draft := tab.untitled
	if draft == nil {
		return
	}
	if !draft.demoEnd.IsZero() {
		if wait := draft.demoEnd.Sub(a.now()); wait > 0 {
			c.After(wait)
		} else {
			draft.saving, draft.demoEnd = false, time.Time{}
		}
	}
	if draft.saving {
		ui.Text(c, "正在保存…").Padding(6, 10).FontSize(theme.FsCap).TextColor(a.tk.Tx3)
	} else if draft.err != "" {
		a.paneActionState(c, draft.err, "重试", func() { a.saveUntitled(tab, nil) })
	}
}

func (a *App) demoUntitled(mode string) {
	if !a.runDemo {
		return
	}
	if mode == "restored" {
		a.newUntitled(a.ide.paneSel)
	}
	tab := a.newUntitled(a.ide.paneSel)
	if mode == "edited" || mode == "saving" || mode == "error" || mode == "restored" || mode == "exit-saving" || mode == "exit-error" {
		text := demo.UntitledText
		tab.buf.Edit(editor.Edit{Text: text})
		tab.st.GoTo(editor.Pos{Col: len(text)})
	}
	switch mode {
	case "saving":
		tab.untitled.saving = true
		tab.untitled.demoEnd = a.now().Add(3 * time.Second)
	case "error":
		tab.untitled.err = demo.UntitledSaveError
	case "restored":
		a.applyProjectRuntime(a.captureRuntime())
	case "exit-saving", "exit-error":
		a.pd = projDlg{kind: "exit-drafts", open: true, exitDraft: &untitledExit{}}
		if mode == "exit-error" {
			a.pd.err = untitledExitError
		}
	}
}
