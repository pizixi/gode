package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/search"
	"gode/internal/theme"
	"gode/internal/workspace"
)

type searchReplaceTask struct {
	cancel           context.CancelFunc
	writing          bool
	stopping         bool
	files, processed int
}

type searchReplacePlan struct {
	files          []search.FileResult
	count, ignored int
}

func (state *searchState) replacePlan(only *search.Match) searchReplacePlan {
	if only != nil {
		if !state.isIgnored(*only) {
			for _, file := range state.res.Files {
				if file.Path == only.Path {
					if index := slices.Index(file.Matches, *only); index >= 0 {
						file.Matches = file.Matches[index : index+1]
						return searchReplacePlan{files: []search.FileResult{file}, count: 1}
					}
					break
				}
			}
		}
		return searchReplacePlan{}
	}
	plan := searchReplacePlan{ignored: len(state.ignored), count: state.res.Total - len(state.ignored)}
	if plan.count == 0 {
		return plan
	}
	if plan.ignored == 0 {
		plan.files = state.res.Files
		return plan
	}
	omitted := make(map[string]int)
	for position := range state.ignored {
		omitted[position.path]++
	}
	plan.files = make([]search.FileResult, 0, min(len(state.res.Files), plan.count))
	for _, file := range state.res.Files {
		keep := len(file.Matches) - omitted[file.Path]
		if keep == 0 {
			continue
		}
		if keep < len(file.Matches) {
			matches := make([]search.Match, 0, keep)
			for _, match := range file.Matches {
				if !state.isIgnored(match) {
					matches = append(matches, match)
				}
			}
			file.Matches = matches
		}
		plan.files = append(plan.files, file)
	}
	return plan
}

func (a *App) prepareSearchReplace(only *search.Match) {
	s := &a.sr
	if !s.done || s.running || s.replaceTask != nil || s.sig != s.signature() {
		return
	}
	plan := s.replacePlan(only)
	if plan.count == 0 {
		return
	}
	r, err := search.NewReplacer(s.q(), s.repl)
	if err != nil {
		a.toast = "替换失败：" + err.Error()
		return
	}
	if only != nil {
		a.writeSearchReplacement(r, plan)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	files := plan.files
	task := &searchReplaceTask{cancel: cancel, files: len(files)}
	gen, repl, preserveCase := s.gen, s.repl, s.pc
	ignored := maps.Clone(s.ignored)
	current := func() bool {
		return gen == s.gen && s.sig == s.signature() && s.repl == repl && s.pc == preserveCase && maps.Equal(s.ignored, ignored)
	}
	s.replaceTask, s.replaceReport = task, ""
	a.bg("准备替换预览", func() func() {
		defer diag.SpanSlow("search", "准备替换预览", 200*time.Millisecond)()
		var samples []string
		for _, f := range files[:min(4, len(files))] {
			if ctx.Err() != nil {
				break
			}
			m := f.Matches[0]
			before, after := r.Sample(m)
			samples = append(samples, f.Path+":"+itoa(m.Line+1)+"\n"+before+" → "+after)
		}
		return func() {
			if s.replaceTask != task {
				return
			}
			s.replaceTask = nil
			stopped := ctx.Err() != nil
			cancel()
			if stopped || !current() {
				return
			}
			body := "涉及 " + itoa(len(files)) + " 个文件。"
			if plan.ignored > 0 {
				body += "已忽略 " + itoa(plan.ignored) + " 处，不会写入。"
			}
			body += "文件已变化或有未保存修改时将跳过。\n\n" + strings.Join(samples, "\n\n")
			if len(files) > len(samples) {
				body += "\n还有 " + itoa(len(files)-len(samples)) + " 个文件"
			}
			a.confirmDlg("替换已列出的 "+itoa(plan.count)+" 处？", body, "执行替换", false, func() {
				if !current() || s.replaceTask != nil {
					a.toast = "替换范围或条件已变化，请重新预览"
					return
				}
				a.writeSearchReplacement(r, plan)
			})
		}
	})
}

const replaceBatchFiles = 32
const replaceBatchBytes = 1 << 20

var errReplacingFile = errors.New("文件正在批量替换，请稍后保存")

func replaceFileKey(fs workspace.FS, path string) string {
	if workspace.IsExternalPath(path) {
		return filepath.Clean(path)
	}
	if diskBacked(fs, path) {
		return filepath.Clean(fs.Abs(path))
	}
	return path
}

func (d *ide) replaceWriteBusy(path string) bool {
	return len(d.replaceWrites) != 0 && d.replaceWrites[replaceFileKey(d.fs, path)]
}

func (a *App) replacementBlocks() map[string]string {
	blocked := make(map[string]string)
	for _, tab := range a.allFileTabs() {
		if !isFileTab(tab) || tab.isUntitled() {
			continue
		}
		key := replaceFileKey(a.ide.fs, tab.path)
		if _, seen := blocked[key]; !seen {
			blocked[key] = ""
		}
		switch {
		case tab.hasEdits():
			blocked[key] = "有未保存的修改"
		case a.ide.textSaves[tab.path] != nil:
			blocked[key] = "文件正在保存"
		case tab.diskRO:
			blocked[key] = "文件为只读"
		case tab.encoding.legacy() || tab.encodingBusy:
			blocked[key] = "文件使用其他编码或正在重开，请在编辑器中修改"
		}
	}
	if tab := a.ide.diffSave; tab != nil {
		blocked[replaceFileKey(a.ide.fs, tab.path)] = "正在保存差异"
	}
	return blocked
}

type replacementRun struct {
	ctx                                    context.Context
	fs                                     workspace.FS
	signature                              string
	task                                   *searchReplaceTask
	plan                                   searchReplacePlan
	replacer                               search.Replacer
	blocked                                map[string]string
	written, skipped, skippedHits, omitted int
	issues                                 []string
}

type replacedFile struct {
	text, issue string
	count       int
	snap        diskSnap
}

func (a *App) writeSearchReplacement(replacer search.Replacer, plan searchReplacePlan) {
	a.advanceReplacement(a.beginReplacement(replacer, plan))
}

func (a *App) beginReplacement(replacer search.Replacer, plan searchReplacePlan) *replacementRun {
	ctx, cancel := context.WithCancel(context.Background())
	task := &searchReplaceTask{cancel: cancel, files: len(plan.files), writing: true}
	a.sr.replaceTask, a.sr.replaceReport = task, ""
	if history, fs := a.historyWriter(), a.ide.fs; history != nil {
		replacer.OnWritten = func(path, before string) { history.record(fs.Abs(path), "替换前", normEOL(before)) }
	}
	return &replacementRun{ctx: ctx, fs: a.ide.fs, signature: a.sr.signature(), task: task, plan: plan, replacer: replacer, blocked: a.replacementBlocks()}
}

func (a *App) advanceReplacement(run *replacementRun) {
	task := run.task
	for a.sr.replaceTask == task && a.ide.fs == run.fs {
		if run.ctx.Err() != nil || task.processed == task.files {
			a.finishReplacement(run)
			return
		}
		files := run.plan.files[task.processed:min(task.processed+replaceBatchFiles, task.files)]
		blocked := run.blocked
		if task.processed != 0 {
			blocked = a.replacementBlocks()
			for key, reason := range run.blocked {
				if reason != "" {
					blocked[key] = reason
				}
			}
		}
		keys := make([]string, len(files))
		a.ide.replaceWrites = make(map[string]bool, len(files))
		for index, file := range files {
			key := replaceFileKey(run.fs, file.Path)
			keys[index] = key
			if blocked[key] == "" {
				a.ide.replaceWrites[key] = true
			}
		}
		a.bg("执行批量替换", func() func() {
			defer diag.SpanSlow("search", "执行一批替换", 300*time.Millisecond, "files", len(files))()
			results := run.writeBatch(files, keys, blocked)
			return func() {
				if a.sr.replaceTask != task || a.ide.fs != run.fs {
					return
				}
				a.ide.replaceWrites = nil
				a.applyReplacementBatch(run, files, keys, results)
				task.processed += len(results)
				if a.win != nil {
					a.advanceReplacement(run)
				}
			}
		})
		if a.win != nil {
			return
		}
	}
}

func (run *replacementRun) writeBatch(files []search.FileResult, keys []string, blocked map[string]string) []replacedFile {
	results := make([]replacedFile, 0, len(files))
	retained := 0
	for index, file := range files {
		if run.ctx.Err() != nil || retained >= replaceBatchBytes {
			break
		}
		reason, wasOpen := blocked[keys[index]]
		result := replacedFile{issue: reason}
		if result.issue == "" {
			text, count, err := run.replacer.WriteFileContext(run.ctx, run.fs, file)
			if err != nil && run.ctx.Err() != nil && errors.Is(err, run.ctx.Err()) {
				break
			}
			if err != nil {
				result.issue = err.Error()
			} else {
				result.text, result.count = text, count
				retained += len(text)
				if count != 0 && wasOpen && diskBacked(run.fs, file.Path) {
					if info, statErr := os.Stat(run.fs.Abs(file.Path)); statErr == nil && info.Size() == int64(len(text)) {
						result.snap = diskSnap{mod: info.ModTime(), size: info.Size()}
					}
				}
			}
		}
		results = append(results, result)
	}
	return results
}

func (a *App) applyReplacementBatch(run *replacementRun, files []search.FileResult, keys []string, results []replacedFile) {
	open := make(map[string][]*ideTab)
	for _, tab := range a.allFileTabs() {
		if isFileTab(tab) && !tab.isUntitled() && !tab.diff {
			key := replaceFileKey(run.fs, tab.path)
			open[key] = append(open[key], tab)
		}
	}
	for index, result := range results {
		file := files[index]
		if result.issue != "" {
			run.skipped++
			run.skippedHits += len(file.Matches)
			run.note(file.Path, result.issue)
		} else if result.count > 0 {
			run.written += result.count
			if a.syncReplacement(open[keys[index]], result) {
				run.note(file.Path, "写入期间出现新的编辑，已保留草稿，请比较差异")
			}
		}
	}
}

func (a *App) syncReplacement(tabs []*ideTab, result replacedFile) bool {
	conflict := slices.ContainsFunc(tabs, (*ideTab).hasEdits)
	var reopen []*ideTab
	for index, tab := range tabs {
		if !result.snap.mod.IsZero() {
			a.setDiskSnap(tab.path, result.snap)
		}
		if tab.textLoad != nil || tab.restoring {
			a.ide.detachTextLoad(tab)
			tab.restoring = false
			reopen = append(reopen, tab)
		}
		if conflict {
			a.ide.extSetState(tab.path, extChanged)
		} else if index == 0 || tab.path != tabs[0].path {
			a.ide.syncSavedFile(tab.path, result.text)
		}
	}
	for _, tab := range reopen {
		a.startTextOpen(tab)
	}
	return conflict
}

func (run *replacementRun) note(path, reason string) {
	if len(run.issues) < 5 {
		run.issues = append(run.issues, path+"："+reason)
	} else {
		run.omitted++
	}
}

func (a *App) finishReplacement(run *replacementRun) {
	run.task.cancel()
	a.sr.replaceTask = nil
	a.ide.replaceWrites = nil
	a.ide.invalidate()
	lines := []string{"已替换 " + itoa(run.written) + " 处"}
	if run.plan.ignored > 0 {
		lines[0] += " · 已忽略 " + itoa(run.plan.ignored) + " 处"
	}
	if run.skipped > 0 {
		lines[0] += " · 跳过 " + itoa(run.skipped) + " 个文件（" + itoa(run.skippedHits) + " 处）"
	}
	remaining := run.task.files - run.task.processed
	if remaining > 0 {
		lines[0] += " · 已停止，剩余 " + itoa(remaining) + " 个文件"
	}
	lines = append(lines, run.issues...)
	if run.omitted > 0 {
		lines = append(lines, "还有 "+itoa(run.omitted)+" 条文件说明未列出")
	}
	if a.sr.signature() == run.signature {
		a.sr.replaceReport, a.toast = strings.Join(lines, "\n"), lines[0]
	} else {
		a.sr.replaceReport, a.toast = "", "上一次替换："+lines[0]
	}
	log.Info("替换完成", "写入", run.written, "跳过文件", run.skipped, "忽略", run.plan.ignored, "未处理", remaining)
	a.searchProject(true, a.sr.signature() == run.signature)
}

func (a *App) searchReplaceFeedback(c *ui.Context) {
	s := &a.sr
	if task := s.replaceTask; task != nil {
		ui.Row(c).Padding(2, 8).Gap(4).AlignItems(ui.Center).Children(func() {
			label := "正在准备替换预览…"
			if task.writing {
				label = "已处理 " + itoa(task.processed) + " / " + itoa(task.files) + " 个文件…"
			}
			if task.stopping {
				label = "正在停止…"
			}
			ui.Text(c, label).TextColor(a.tk.Tx2).FontSize(theme.FsCap).Grow(1).MinWidth(0)
			kit.Btn(c, "停止", kit.BtnOpt{Small: true, Disabled: task.stopping}).OnClick(func() {
				task.stopping = true
				task.cancel()
			})
		})
	} else if s.replaceReport != "" {
		ui.Row(c).AlignItems(ui.Start).Padding(2, 8).Children(func() {
			ui.Text(c, s.replaceReport).FontSize(theme.FsCap).TextColor(a.tk.Tx2).Grow(1).MinWidth(0)
			kit.Ib(c, "x", kit.IbOpt{Small: true, Tip: "收起替换结果"}).OnClick(func() { s.replaceReport = "" })
		})
	}
}

func (a *App) demoSearchReplace(mode string) {
	if _, sandbox := workspace.Unwrap(a.ide.fs).(*workspace.Mem); !a.runDemo || !sandbox {
		return
	}
	a.OpenSearch()
	a.sr.inc = "src/router.rs, tests/router_test.rs"
	a.sr.demoReplace = mode
	a.SetSearch("match_path", "find_route", true)
}

func (a *App) showDemoReplacement(mode string) {
	s := &a.sr
	switch mode {
	case "preview":
		a.replaceAll()
	case "writing":
		files := len(s.replacePlan(nil).files)
		s.replaceTask = &searchReplaceTask{writing: true, files: files, cancel: func() {
			s.replaceTask = nil
			s.replaceReport = "已替换 0 处 · 已停止，剩余 " + itoa(files) + " 个文件"
		}}
	case "report", "protected", "editing":
		if mode == "protected" {
			for _, file := range s.res.Files {
				if file.Path == "src/router.rs" && len(file.Matches) > 0 && !s.isIgnored(file.Matches[0]) {
					s.toggleIgnored(file.Matches[0])
				}
			}
		}
		if replacer, err := search.NewReplacer(s.q(), s.repl); err == nil {
			run := a.beginReplacement(replacer, s.replacePlan(nil))
			if mode == "editing" {
				a.ide.openFile("src/router.rs", true)
				if tab := a.ide.cur(); tab != nil && tab.buf != nil && !tab.dirty() {
					tab.buf.Set("// 尚未保存的本地编辑\n" + tab.buf.String())
				}
			}
			a.advanceReplacement(run)
		}
	}
}
