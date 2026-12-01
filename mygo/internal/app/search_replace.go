package app

import (
	"context"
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

func (a *App) prepareSearchReplace(picks []search.Match, preview bool) {
	s := &a.sr
	if len(picks) == 0 || s.running || s.replaceTask != nil {
		return
	}
	grouped := make(map[string][]search.Match)
	for _, m := range picks {
		grouped[m.Path] = append(grouped[m.Path], m)
	}
	var files []search.FileResult
	for _, f := range s.res.Files {
		if ms := grouped[f.Path]; len(ms) > 0 {
			files = append(files, search.FileResult{Path: f.Path, Digest: f.Digest, Matches: ms})
		}
	}
	if len(files) == 0 {
		return
	}
	r, err := search.NewReplacer(s.q(), s.repl)
	if err != nil {
		a.toast = "替换失败：" + err.Error()
		return
	}
	if !preview || a.win == nil {
		a.writeSearchReplacement(r, files)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	task := &searchReplaceTask{cancel: cancel, files: len(files)}
	gen, count := s.gen, len(picks)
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
			if gen != s.gen || stopped {
				return
			}
			body := "涉及 " + itoa(len(files)) + " 个文件。文件已变化或有未保存修改时将跳过。\n\n" + strings.Join(samples, "\n\n")
			if len(files) > len(samples) {
				body += "\n还有 " + itoa(len(files)-len(samples)) + " 个文件"
			}
			a.confirmDlg("替换已列出的 "+itoa(count)+" 处？", body, "执行替换", false, func() {
				if s.gen == gen && s.replaceTask == nil {
					a.writeSearchReplacement(r, files)
				}
			})
		}
	})
}

func (a *App) writeSearchReplacement(r search.Replacer, files []search.FileResult) {
	s, d := &a.sr, a.ide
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
		written, skipped, remaining := 0, 0, 0
		var issues, reload []string
		updates := make(map[string]string)
		budget := workspace.MaxRead
		skip := func(path, why string) {
			skipped++
			if len(issues) < 5 {
				issues = append(issues, path+"："+why)
			}
		}
		for i, f := range files {
			if ctx.Err() != nil {
				remaining = len(files) - i
				break
			}
			if why := blocked[f.Path]; why != "" {
				skip(f.Path, why)
				continue
			}
			out, n, err := r.WriteFile(fs, f)
			if err != nil {
				skip(f.Path, err.Error())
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
			if skipped > 0 {
				lines[0] += " · 跳过 " + itoa(skipped) + " 个文件"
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
	if !a.runDemo {
		return
	}
	a.OpenSearch()
	a.SetSearch("match_path", "find_route", true)
	report := "已替换 2 处 · 跳过 1 个文件\nsrc/router.rs：有未保存的修改"
	switch mode {
	case "preview":
		a.confirmDlg("替换已列出的 4 处？", "涉及 2 个文件。文件已变化或有未保存修改时将跳过。\n\nsrc/router.rs:17\nmatch_path → find_route", "执行替换", false, func() {
			a.sr.replaceReport = report
		})
	case "writing":
		a.sr.replaceTask = &searchReplaceTask{writing: true, files: 2, cancel: func() {
			a.sr.replaceTask = nil
			a.sr.replaceReport = report
		}}
	case "report":
		a.sr.replaceReport = report
	}
}
