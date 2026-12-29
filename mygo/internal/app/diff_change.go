package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
	"gode/internal/vcs"
	"gode/internal/workspace"
)

var errDiffDiskChanged = errors.New("工作区文件已变化。已保留差异中的修改，请打开文件对照。")

type diffSource struct {
	fs              workspace.FS
	repo            vcs.Repo
	kind, path, rel string
	demo            bool
}

func (a *App) sourceForDiff(kind, path string) diffSource {
	repo, rel := a.repoAt(path)
	return diffSource{fs: a.ide.fs, repo: repo, kind: kind, path: path, rel: rel, demo: a.runDemo}
}

func (s diffSource) read(ctx context.Context) (old, work, label string, missing bool, err error) {
	blob := func(rev string) (string, error) {
		if cli, ok := s.repo.(*vcs.CLI); ok {
			text, err := cli.ReadBlob(ctx, rev, s.rel, workspace.MaxRead)
			if errors.Is(err, vcs.ErrBlobTooLarge) {
				return "", workspace.ErrTooLarge
			}
			return text, err
		}
		if s.repo == nil {
			return "", nil
		}
		if rev == "" {
			if text, ok := s.repo.Index(s.rel); ok {
				return text, nil
			}
			rev = "HEAD"
		}
		text, _ := s.repo.Show(rev, s.rel)
		return text, nil
	}
	if s.kind == dkStaged {
		label = "HEAD ↔ 暂存区"
		old, err = blob("HEAD")
		if err == nil {
			work, err = blob("")
		}
		if err != nil {
			return
		}
		if s.demo && old == work {
			work, _ = s.fs.Read(s.path)
		}
		return
	}
	work, err = workspace.ReadLimitContext(ctx, s.fs, s.path, workspace.MaxRead)
	if errors.Is(err, os.ErrNotExist) {
		missing, err = true, nil
	}
	if err != nil {
		return
	}
	if s.kind == dkWork {
		old, err = blob("")
		return old, work, "暂存区 ↔ 工作区", missing, err
	}
	old, err = blob("HEAD")
	return old, work, "HEAD ↔ 工作区", missing, err
}

func (a *App) changeDiffHunk(tab *ideTab, index int, verb string, staged bool) {
	hunks := tab.dv.Hunks()
	if index >= 0 && index < len(hunks) {
		a.changeDiff(tab, verb, "此块", staged, hunks[index:index+1])
	}
}

func (a *App) changeDiff(tab *ideTab, verb, target string, staged bool, hunks []editor.DiffHunk) {
	if tab.diffBusy || a.sc.busy != "" {
		return
	}
	if len(hunks) == 0 {
		tab.diffIssue = "所选行没有差异"
		return
	}
	if tab.hasEdits() || a.anyDirtyForPath(tab.path) {
		tab.diffIssue = "请先保存这个文件的修改，再处理差异。"
		return
	}
	src := a.sourceForDiff(tab.dk, tab.path)
	if staged && src.repo == nil {
		tab.diffIssue = "文件所在的 Git 仓库已不可用"
		return
	}
	beforeOld, beforeNew, beforeMissing := tab.dvOld, tab.dvNew, tab.diffWorkMissing
	tab.cancelDiffLoad()
	what := verb + target
	tab.diffBusy, tab.diffIssue, a.sc.busy = true, "", what
	a.bg("写入选中的差异", func() func() {
		defer diag.SpanSlow("scm", what, 400*time.Millisecond, "path", src.path)()
		old, work, _, missing, err := src.read(context.Background())
		stale := err == nil && (old != beforeOld || work != beforeNew || missing != beforeMissing)
		var written string
		if err == nil && !stale {
			toOld := staged && src.kind == dkWork
			written = applyDiffHunks(old, work, hunks, toOld)
			if staged {
				err = src.repo.StageContent(src.rel, written)
			} else {
				err = src.fs.Write(src.path, written)
			}
			if err == nil {
				if toOld {
					old = written
				} else {
					work = written
					missing = false
				}
			}
		}
		return func() {
			tab.diffBusy = false
			if a.ide.fs != src.fs {
				return
			}
			if a.sc.busy == what {
				a.sc.busy = ""
			}
			if err != nil {
				tab.diffIssue = what + "失败：" + vcs.FriendlyErr(err.Error())
				log.Warn("写入差异失败", "path", src.path, "err", err)
				return
			}
			a.applyDiffSource(tab, old, work, missing)
			if stale {
				tab.diffIssue = "暂存区或工作区已变化。差异已刷新，请重新选择。"
				if a.ide.diffSelTab == tab {
					a.ide.diffSelTab = nil
				}
			} else {
				a.toast = "已" + what
				log.Info(what, "path", src.path)
				if !staged {
					a.ide.invalidate()
					a.ide.syncSavedFile(src.path, written)
				}
			}
			a.sc.last = time.Time{}
			a.sc.loading = false
			a.sc.gen++
		}
	})
}

func (a *App) applyDiffSource(tab *ideTab, old, work string, missing bool) {
	tab.dvOld = old
	if !tab.dv.New.Modified() {
		tab.dvNew, tab.diffWorkMissing = work, missing
	}
	old, work = normEOL(old), normEOL(work)
	if a.diffIgnoreWS() {
		// 对齐只读侧，工作区缓冲区始终保留可写回的真实文本。
		old = alignWSForDiff(work, old)
	}
	if tab.dv.Old.String() != old {
		tab.dv.Old.Reset(old)
	}
	if !tab.dv.New.Modified() && tab.dv.New.String() != work {
		tab.dv.New.Reset(work)
	}
	a.syncDiffAnns(tab)
}

func validateDiffVersion(fs workspace.FS, path, base string, missing bool) error {
	disk, err := workspace.ReadLimit(fs, path, workspace.MaxRead)
	if errors.Is(err, os.ErrNotExist) {
		if missing {
			return nil
		}
		return errDiffDiskChanged
	}
	if err != nil {
		return err
	}
	if missing || disk != base {
		return errDiffDiskChanged
	}
	return nil
}

func (a *App) saveDiffEdits(tab *ideTab) {
	if !tab.hasEdits() || tab.dk == dkStaged || tab.diffBusy {
		return
	}
	d := a.ide
	if d.diffSave != nil || d.textSaves[tab.path] != nil || a.sc.busy != "" || a.sr.replaceTask != nil && a.sr.replaceTask.writing {
		tab.diffIssue = "工作区正在写入，请稍后保存差异。"
		return
	}
	if a.anyDirtyForPath(tab.path) {
		tab.diffIssue = "同一文件还有未保存的编辑，请打开文件对照。"
		return
	}
	const action = "保存差异"
	fs, p := d.fs, tab.path
	base, missing := tab.dvNew, tab.diffWorkMissing
	text, version := tab.dv.New.String(), tab.dv.New.Version()
	tab.cancelDiffLoad()
	tab.keepEditedPreview()
	tab.diffBusy, tab.diffIssue = true, ""
	d.diffSave, a.sc.busy = tab, action
	a.bg(action, func() func() {
		defer diag.SpanSlow("scm", action, 200*time.Millisecond, "path", p)()
		written := withEOL(text, detectEOL(base))
		err := validateDiffVersion(fs, p, base, missing)
		if err == nil {
			err = fs.Write(p, written)
		}
		return func() {
			tab.diffBusy = false
			if a.ide != d || d.fs != fs || d.diffSave != tab {
				return
			}
			d.diffSave = nil
			if a.sc.busy == action {
				a.sc.busy = ""
			}
			if err != nil {
				if errors.Is(err, errDiffDiskChanged) {
					tab.diffIssue = err.Error()
				} else {
					tab.diffIssue = "保存差异失败：" + saveErrorText(err)
				}
				log.Warn("保存差异失败", "path", p, "err", err)
				return
			}
			d.finishDiffSave(tab, written, version)
			a.sc.last = time.Time{}
			a.sc.loading = false
			a.sc.gen++
			log.Info("已保存差异", "path", p)
		}
	})
}

func (d *ide) finishDiffSave(tab *ideTab, written string, version uint64) {
	tab.dvNew, tab.diffWorkMissing = written, false
	if tab.dv.New.Version() == version {
		tab.dv.New.MarkSaved()
	}
	d.invalidate()
	d.syncSavedFile(tab.path, written)
}

func (a *App) diffOperationBar(c *ui.Context, tab *ideTab) {
	if !tab.diffBusy && tab.diffIssue == "" && tab.diffLoadMessage == "" {
		return
	}
	ui.Row(c).Gap(8).Padding(4, 8).Background(a.tk.WarnSoft).AlignItems(ui.Center).Shrink(0).Children(func() {
		label := tab.diffIssue
		if label == "" {
			label = tab.diffLoadMessage
		}
		if tab.diffBusy {
			label = "正在核对版本并写入…"
		}
		ui.Text(c, label).FontSize(theme.FsCap).TextColor(a.tk.Tx2).Grow(1).MinWidth(0)
		if !tab.diffBusy {
			kit.Btn(c, "刷新差异", kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(func() { a.reloadDiffSource(tab) })
		}
	})
}

func (a *App) reloadDiffSource(tab *ideTab) {
	if tab.diffBusy {
		return
	}
	src := a.sourceForDiff(tab.dk, tab.path)
	tab.cancelDiffLoad()
	tab.diffLoadMessage = ""
	tab.diffBusy = true
	a.bg("刷新差异", func() func() {
		defer diag.SpanSlow("scm", "刷新差异", 250*time.Millisecond)()
		old, work, _, missing, err := src.read(context.Background())
		return func() {
			tab.diffBusy = false
			if a.ide.fs == src.fs {
				if err != nil {
					tab.diffIssue = "刷新失败：" + err.Error()
				} else {
					tab.diffIssue = ""
					a.refreshLoadedDiff(tab, old, work, missing)
				}
			}
		}
	})
}

func (a *App) demoDiffOperation(mode string) {
	if !a.runDemo {
		return
	}
	a.openDiffKind(dkWork, "src/router.rs", true)
	if tab := a.ide.cur(); tab != nil && tab.diff {
		switch mode {
		case "busy":
			tab.diffBusy = true
		case "stale":
			tab.diffIssue = "暂存区或工作区已变化。差异已刷新，请重新选择。"
		case "save-stale":
			tab.diffIssue = errDiffDiskChanged.Error()
		case "error":
			tab.diffIssue = "写入失败。请检查文件权限后重试。"
		}
	}
}

func selectedDiffHunks(hunks []editor.DiffHunk, sel editor.DiffLineRange) []editor.DiffHunk {
	var picked []editor.DiffHunk
	for _, h := range hunks {
		from, to, otherFrom, otherTo := h.NewStart, h.NewEnd, h.OldStart, h.OldEnd
		if sel.Side == editor.DiffOld {
			from, to, otherFrom, otherTo = otherFrom, otherTo, from, to
		}
		start, end := max(from, sel.Start), min(to, sel.End+1)
		if start >= end {
			continue
		}
		x, y := min(otherTo, otherFrom+start-from), min(otherTo, otherFrom+end-from)
		if end == to {
			y = otherTo
		}
		if sel.Side == editor.DiffOld {
			picked = append(picked, editor.DiffHunk{OldStart: start, OldEnd: end, NewStart: x, NewEnd: y})
		} else {
			picked = append(picked, editor.DiffHunk{OldStart: x, OldEnd: y, NewStart: start, NewEnd: end})
		}
	}
	return picked
}

func applyDiffHunks(old, work string, hunks []editor.DiffHunk, toOld bool) string {
	base, source := work, old
	if toOld {
		base, source = old, work
	}
	baseLines, srcLines := strings.Split(normEOL(base), "\n"), strings.Split(normEOL(source), "\n")
	out := make([]string, 0, len(baseLines))
	at := 0
	for _, h := range hunks {
		b0, b1, s0, s1 := h.NewStart, h.NewEnd, h.OldStart, h.OldEnd
		if toOld {
			b0, b1, s0, s1 = s0, s1, b0, b1
		}
		b0, b1, s0, s1 = min(b0, len(baseLines)), min(b1, len(baseLines)), min(s0, len(srcLines)), min(s1, len(srcLines))
		if b0 < at || b1 < b0 || s0 < 0 || s1 < s0 {
			return base
		}
		out = append(out, baseLines[at:b0]...)
		out = append(out, srcLines[s0:s1]...)
		at = b1
	}
	out = append(out, baseLines[at:]...)
	return withEOL(strings.Join(out, "\n"), detectEOL(base))
}
