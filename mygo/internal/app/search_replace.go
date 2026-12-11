package app

import (
	"context"
	"maps"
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
	cancel   context.CancelFunc
	writing  bool
	stopping bool
	files    int
}

type searchReplacePlan struct {
	files          []search.FileResult
	count, ignored int
}

func (s *searchState) replacePlan(only *search.Match) searchReplacePlan {
	var plan searchReplacePlan
	for _, file := range s.res.Files {
		if only != nil {
			if file.Path != only.Path || s.isIgnored(*only) {
				continue
			}
			file.Matches = []search.Match{*only}
		} else if len(s.ignored) != 0 {
			matches := file.Matches
			if first := slices.IndexFunc(matches, s.isIgnored); first >= 0 {
				kept := make([]search.Match, 0, len(matches)-1)
				kept = append(kept, matches[:first]...)
				for _, match := range matches[first+1:] {
					if !s.isIgnored(match) {
						kept = append(kept, match)
					}
				}
				plan.ignored += len(matches) - len(kept)
				file.Matches = kept
			}
		}
		if len(file.Matches) != 0 {
			plan.files = append(plan.files, file)
			plan.count += len(file.Matches)
		}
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

func (a *App) writeSearchReplacement(r search.Replacer, plan searchReplacePlan) {
	s, d := &a.sr, a.ide
	files := plan.files
	fs := d.fs
	blocked, opened := make(map[string]string), make(map[string]bool)
	if tab := d.diffSave; tab != nil {
		blocked[tab.path] = "正在保存差异"
	}
	for _, tab := range a.allFileTabs() {
		if isFileTab(tab) {
			opened[tab.path] = true
			if tab.hasEdits() {
				blocked[tab.path] = "有未保存的修改"
			} else if tab.encoding.legacy() {
				blocked[tab.path] = "文件使用其他编码，请在编辑器中修改"
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	task := &searchReplaceTask{cancel: cancel, files: len(files), writing: true}
	s.replaceTask, s.replaceReport = task, ""
	a.bg("执行批量替换", func() func() {
		defer diag.SpanSlow("search", "执行批量替换", 300*time.Millisecond, "files", len(files))()
		written, skipped, skippedHits, remaining := 0, 0, 0, 0
		var issues, reload []string
		updates := make(map[string]string)
		budget := workspace.MaxRead
		skip := func(file search.FileResult, why string) {
			skipped++
			skippedHits += len(file.Matches)
			if len(issues) < 5 {
				issues = append(issues, file.Path+"："+why)
			}
		}
		for i, f := range files {
			if ctx.Err() != nil {
				remaining = len(files) - i
				break
			}
			if why := blocked[f.Path]; why != "" {
				skip(f, why)
				continue
			}
			out, n, err := r.WriteFile(fs, f)
			if err != nil {
				skip(f, err.Error())
				continue
			}
			written += n
			if n > 0 && opened[f.Path] {
				if len(out) <= budget {
					updates[f.Path] = out
					budget -= len(out)
				} else {
					reload = append(reload, f.Path)
				}
			}
		}
		return func() {
			cancel()
			if s.replaceTask != task || d.fs != fs {
				return
			}
			s.replaceTask = nil
			d.invalidate()
			for path, text := range updates {
				d.syncSavedFile(path, text)
			}
			a.reloadReplacedTabs(fs, reload)
			lines := []string{"已替换 " + itoa(written) + " 处"}
			if plan.ignored > 0 {
				lines[0] += " · 已忽略 " + itoa(plan.ignored) + " 处"
			}
			if skipped > 0 {
				lines[0] += " · 跳过 " + itoa(skipped) + " 个文件（" + itoa(skippedHits) + " 处）"
			}
			if remaining > 0 {
				lines[0] += " · 已停止，剩余 " + itoa(remaining) + " 个文件"
			}
			lines = append(lines, issues...)
			if skipped > len(issues) {
				lines = append(lines, "还有 "+itoa(skipped-len(issues))+" 个文件未修改")
			}
			s.replaceReport, a.toast = strings.Join(lines, "\n"), lines[0]
			log.Info("替换完成", "写入", written, "跳过", skipped, "未处理", remaining)
			a.runSearch(true)
		}
	})
}

func (a *App) reloadReplacedTabs(fs workspace.FS, paths []string) {
	if len(paths) == 0 || a.ide.fs != fs {
		return
	}
	p := paths[0]
	a.bg("刷新已替换的标签", func() func() {
		defer diag.SpanSlow("search", "刷新已替换的标签", 100*time.Millisecond)()
		text, err := fs.Read(p)
		return func() {
			if a.ide.fs != fs {
				return
			}
			if err == nil {
				a.ide.syncSavedFile(p, text)
			}
			a.reloadReplacedTabs(fs, paths[1:])
		}
	})
}

func (a *App) searchReplaceFeedback(c *ui.Context) {
	s := &a.sr
	if task := s.replaceTask; task != nil {
		ui.Row(c).Padding(2, 8).Gap(4).AlignItems(ui.Center).Children(func() {
			label := "正在准备替换预览…"
			if task.writing {
				label = "正在写入 " + itoa(task.files) + " 个文件…"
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
	case "report", "protected":
		if mode == "protected" {
			for _, file := range s.res.Files {
				if file.Path == "src/router.rs" && len(file.Matches) > 0 && !s.isIgnored(file.Matches[0]) {
					s.toggleIgnored(file.Matches[0])
				}
			}
		}
		if replacer, err := search.NewReplacer(s.q(), s.repl); err == nil {
			a.writeSearchReplacement(replacer, s.replacePlan(nil))
		}
	}
}
