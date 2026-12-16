package app

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/demo"
	"gode/internal/diag"
	"gode/internal/lsp"
	"gode/internal/workspace"
)

// 重命名在内存中整批提交。预览期间关闭文件、替换缓冲区或编辑都会使计划失效。
type renameFile struct {
	path   string
	buffer *editor.Buffer
	before editor.Snapshot
	loaded *ideTab
	edits  []editor.Edit
}

func (a *App) renameUnavailable(word, to, reason string) {
	a.confirmDlg("无法重命名符号", reason+"。可在项目中逐项预览同名文本。", "按文本查找", false, func() {
		a.OpenSearch()
		s := &a.sr
		s.query, s.repl, s.showRepl = word, to, true
		s.cs, s.word, s.re, s.pc = true, true, false, false
		s.inc, s.exc, s.scope, s.includeIgnored = "", "", "", false
		a.runSearch(true)
	})
}

func (a *App) requestRename(word, to string, preview bool) {
	d := a.ide
	tab, ov := d.cur(), d.ov
	a.closeOv()
	if !isFileTab(tab) || tab.diff || tab.buf == nil || tab.st == nil || tab.diskRO || word == "" || to == "" || to == word || strings.ContainsAny(to, " \t\r\n") {
		return
	}
	if ov.renameTab != nil && (ov.renameTab != tab || ov.renameVersion != tab.buf.Version()) {
		a.toast = "文件已变化，请重新重命名"
		return
	}
	d.renameSeq++
	seq, fs := d.renameSeq, d.fs
	opened := make(map[string]renameFile)
	for _, t := range a.allFileTabs() {
		if isFileTab(t) && !t.diff && t.buf != nil {
			opened[t.path] = renameFile{path: t.path, buffer: t.buf, before: t.buf.Snapshot()}
		}
	}
	origin := opened[tab.path]
	current := func() bool {
		return a.ide == d && d.fs == fs && seq == d.renameSeq && d.cur() == tab && tab.path == origin.path && tab.buf == origin.buffer && tab.buf.Version() == origin.before.Version()
	}
	if a.demoWs() && !diskBacked(fs, tab.path) && tab.path == "src/router.rs" && word == "normalize" {
		refs, _ := demo.RefPanelDemo(word)
		for _, ref := range refs {
			if ref.Path == tab.path && ref.Line < origin.before.LineCount() && origin.before.Line(ref.Line) == ref.Text {
				start := origin.before.LineStart(ref.Line) + ref.Col
				origin.edits = append(origin.edits, editor.Edit{Start: start, End: start + len(word), Text: to})
			}
		}
		if len(origin.edits) > 0 {
			a.presentRename([]renameFile{origin}, word, to, preview, current)
			return
		}
	}
	s := a.lspReadyFor(tab.path)
	uri := lsp.PathToURI(a.absPath(tab.path))
	if s == nil || !s.syncBufferNow(tab, uri) {
		a.renameUnavailable(word, to, "语言服务尚未就绪")
		return
	}
	pos, paths, client := lspPos(tab, tab.st.Cursor()), a.lspPaths(), s.c
	ideLog.Info("请求符号重命名", "path", tab.path)
	a.bg("准备符号重命名", func() func() {
		defer diag.SpanSlow("lsp", "准备符号重命名", 300*time.Millisecond)()
		var plan []renameFile
		err := errors.New("无法同步文档")
		if s.barrier() {
			var changes map[string][]lsp.TextEdit
			changes, err = client.Rename(uri, pos, to)
			if err == nil {
				plan, err = prepareRename(fs, paths, opened, changes)
			}
		}
		return func() {
			if !current() || a.lspH.sess[s.root+"|"+s.spec.ID] != s || s.c != client || a.pd.open {
				return
			}
			if err != nil || len(plan) == 0 {
				ideLog.Warn("语言服务未能重命名", "err", err)
				a.renameUnavailable(word, to, "语言服务没有提供可安全应用的修改")
				return
			}
			a.presentRename(plan, word, to, preview, current)
		}
	})
}

func prepareRename(fs workspace.FS, paths lspPaths, opened map[string]renameFile, changes map[string][]lsp.TextEdit) ([]renameFile, error) {
	var plan []renameFile
	seen := make(map[string]bool)
	for uri, edits := range changes {
		if len(edits) == 0 {
			continue
		}
		path, local := paths.resolve(lsp.URIToPath(uri))
		if !local || seen[path] {
			return nil, errors.New("重命名包含项目外文件或重复目标")
		}
		seen[path] = true
		file, open := opened[path]
		if !open {
			raw, err := workspace.ReadLimit(fs, path, workspace.MaxRead)
			if err != nil {
				return nil, err
			}
			tab := &ideTab{id: path, path: path}
			loader := ide{fs: fs}
			loader.decodeTab(tab, raw, nil)
			if tab.buf == nil {
				return nil, errors.New(tab.err)
			}
			file = renameFile{path: path, buffer: tab.buf, before: tab.buf.Snapshot(), loaded: tab}
		}
		for _, change := range edits {
			edit, valid := completionRange(file.before, change.Range)
			if !valid {
				return nil, errors.New("重命名位置无效")
			}
			edit.Text = normEOL(change.NewText)
			if file.before.Slice(edit.Start, edit.End) != edit.Text {
				file.edits = append(file.edits, edit)
			}
		}
		slices.SortStableFunc(file.edits, func(x, y editor.Edit) int { return cmp.Or(cmp.Compare(x.Start, y.Start), cmp.Compare(x.End, y.End)) })
		for i := 1; i < len(file.edits); i++ {
			if file.edits[i].Start < file.edits[i-1].End {
				return nil, errors.New("重命名范围重叠")
			}
		}
		if len(file.edits) > 0 {
			plan = append(plan, file)
		}
	}
	slices.SortFunc(plan, func(x, y renameFile) int { return strings.Compare(x.path, y.path) })
	return plan, nil
}

func (a *App) presentRename(plan []renameFile, word, to string, preview bool, current func() bool) {
	total := 0
	for _, file := range plan {
		total += len(file.edits)
	}
	apply := func() {
		if !current() || !a.applyRenamePlan(plan) {
			a.toast = "文件已变化，请重新重命名"
			return
		}
		a.toast = fmt.Sprintf("已重命名 %d 处（%d 个文件）", total, len(plan))
		ideLog.Info("应用符号重命名", "files", len(plan), "edits", total)
	}
	if !preview && len(plan) == 1 && plan[0].loaded == nil {
		apply()
		return
	}
	a.confirmDlg("重命名 "+itoa(total)+" 处？", word+" → "+to+"\n修改将应用到编辑器，可撤销。", "应用修改", false, apply)
	a.pd.renameFiles = plan
}

func (a *App) applyRenamePlan(plan []renameFile) bool {
	d := a.ide
	for _, f := range plan {
		t := d.tab(d.filePath(f.path))
		if d.replaceWriteBusy(f.path) || d.extmodStates[f.path] != extUnchanged || f.before.Version() != f.buffer.Version() {
			return false
		}
		if f.loaded != nil {
			if t != nil {
				return false
			}
		} else if t == nil || t.buf != f.buffer || t.diskRO || t.encodingBusy {
			return false
		}
	}
	d.renameUndo = make(map[string]uint64)
	for _, f := range plan {
		if f.loaded != nil {
			d.tabs = append(d.tabs, f.loaded)
		}
		f.buffer.Edit(f.edits...)
		d.renameUndo[f.path] = f.buffer.Version()
		delete(d.symCache, f.path)
	}
	d.symEpoch++
	return true
}

func (d *ide) canUndoRename() bool {
	if len(d.renameUndo) < 2 {
		return false
	}
	for path, version := range d.renameUndo {
		t := d.tab(path)
		if t == nil || t.buf == nil || t.diskRO || t.buf.Version() != version || !t.buf.CanUndo() {
			return false
		}
	}
	return true
}

func (a *App) undoRename() {
	d := a.ide
	if !d.canUndoRename() {
		return
	}
	for path := range d.renameUndo {
		d.tab(path).buf.Undo()
	}
	d.renameUndo = nil
	a.toast = "已撤销跨文件重命名"
}
