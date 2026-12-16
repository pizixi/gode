package app

import (
	"context"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
	"gode/internal/vcs"
)

type inlineDiff struct {
	line    int
	version uint64
	buffer  *editor.Buffer
	clean   bool
	change  *ideTab
	index   int
	message string
	cancel  context.CancelFunc
}

func (tab *ideTab) closeInline() {
	if tab.inline != nil {
		tab.inline.cancel()
		tab.inline = nil
	}
}

func (a *App) inlineInput(tab *ideTab, event ui.InputEvent) bool {
	if tab.inline != nil && event.Kind == ui.InputKeyDown && event.Key == ui.KeyEscape {
		tab.closeInline()
		return true
	}
	if event.Kind != ui.InputPointerDown || event.Button != 0 {
		return false
	}
	tab.closeInline()
	st := tab.st
	if st.DiffBase == nil || tab.encoding.legacy() || tab.encoding.bom != "" || event.X >= st.TextX() {
		return false
	}
	// MyGo 的 Git 竖条宽 3，位于折叠区之前，正文与行号槽各留 4 像素。
	x := st.TextX() - 11
	if !st.NoFolding {
		if r, ok := st.Rect(st.Cursor()); ok {
			x -= r.H * .8
		} else {
			x -= edLineH * edScale * .8
		}
	}
	if event.X < x-2 || event.X > x+5 {
		return false
	}
	y := float64(event.Y) + st.ScrollY()
	line := sort.Search(tab.buf.LineCount(), func(i int) bool { return st.LineTop(i) > y }) - 1
	if line < 0 {
		return false
	}
	a.openInlineDiff(tab, line)
	return true
}

func (a *App) openInlineDiff(tab *ideTab, line int) {
	tab.closeInline()
	src := a.sourceForDiff(dkWork, tab.path)
	if src.repo == nil || tab.buf == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	text := tab.buf.Snapshot()
	view := &inlineDiff{line: line, version: text.Version(), buffer: tab.buf, cancel: cancel}
	tab.inline = view
	limit := a.DiffMaxPref()
	log.Info("打开行内差异", "path", tab.path, "line", line+1)
	a.bg("行内差异", func() func() {
		defer diag.SpanSlow("scm", "行内差异", 150*time.Millisecond)()
		old, work, label, missing, err := src.read(ctx)
		if ctx.Err() != nil {
			return nil
		}
		var change *ideTab
		clean := false
		index := -1
		var message string
		switch {
		case err != nil || missing:
			log.Warn("读取行内差异失败", "err", err, "missing", missing)
			message = "无法加载差异，请重试"
		case vcs.ExceedsDiffLimit(int64(max(len(old), len(work), text.Len())), limit):
			message = "文件超过行内差异上限，请查看全部差异"
		default:
			content := text.String()
			clean = normEOL(work) == content
			dv, media := makeDiffState(src.path, old, content)
			if media == nil {
				for i, h := range dv.Hunks() {
					if h.NewStart <= line && line < max(h.NewEnd, h.NewStart+1) {
						index = i
						break
					}
				}
			}
			if index < 0 {
				message = "此行没有未暂存的改动"
			} else {
				dv.Layout = editor.DiffUnified
				dv.GoToHunk(index)
				change = &ideTab{diff: true, dk: dkWork, path: src.path, dv: dv, dvOld: old, dvNew: work, label: label}
			}
		}
		return func() {
			if tab.inline != view || tab.path != src.path || a.ide.fs != src.fs || ctx.Err() != nil {
				return
			}
			view.index, view.change, view.message = index, change, message
			view.clean = clean
		}
	})
}

func (a *App) restoreInline(tab *ideTab, view *inlineDiff) {
	if tab.inline != view || view.change == nil || tab.buf != view.buffer || tab.buf.Version() != view.version || tab.diskRO {
		return
	}
	dv := view.change.dv
	dv.Revert(view.index)
	setKeepCursor(tab, dv.New.String())
	tab.closeInline()
	a.focusEditor = tab
	log.Info("还原行内差异", "path", tab.path)
}

func (a *App) inlineDiffView(c *ui.Context, tab *ideTab) {
	view := tab.inline
	if view == nil {
		return
	}
	if tab.buf != view.buffer || tab.buf.Version() != view.version || tab != a.ide.cur() {
		tab.closeInline()
		return
	}
	if view.change != nil && view.message != "" && !view.change.diffBusy && view.change.diffIssue == "" {
		tab.closeInline()
		return
	}
	st, t := tab.st, a.tk
	h := min(float32(185), max(68, float32(st.ViewportHeight())*.52))
	y := clampF(float32(st.LineTop(view.line+1)-st.ScrollY()), 0, max(0, float32(st.ViewportHeight())-h))
	box := ui.Column(c).Key("inline-diff").Absolute().Top(y).Left(8).Right(st.Scrollbar.TrackWidth+8).Height(h).ZIndex(1).Background(t.Raised).Border(1, t.Bd2).Radius(t.RSm()).Clip()
	box.Children(func() {
		change := view.change
		ui.Row(c).Height(theme.Px(27)).PaddingX(6).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, "行内差异").Grow(1).MinWidth(0).SingleLine()
			if change != nil && !change.diffBusy && change.diffIssue == "" {
				if kit.Btn(c, "暂存此块", kit.BtnOpt{Small: true, Disabled: !view.clean || tab.dirty() || a.ide.textSaves[tab.path] != nil || tab.diskRO}).Clicked() {
					a.stageHunk(change, view.index)
					if change.diffIssue == "" {
						view.message = "正在暂存…"
					}
				}
				if kit.Btn(c, "还原此块", kit.BtnOpt{Small: true, Disabled: tab.diskRO || change.diffBusy}).Clicked() {
					a.restoreInline(tab, view)
				}
			}
			if kit.Ib(c, "ext", kit.IbOpt{Small: true, Tip: "查看全部差异"}).Clicked() {
				tab.closeInline()
				a.openDiffKind(dkWork, tab.path, true)
			}
			if kit.Ib(c, "x", kit.IbOpt{Small: true, Tip: "关闭行内差异"}).Clicked() {
				tab.closeInline()
			}
		})
		if change == nil || change.diffBusy || change.diffIssue != "" {
			msg := view.message
			if msg == "" {
				msg = "正在加载差异…"
			}
			if change != nil && change.diffIssue != "" {
				msg = change.diffIssue
			}
			ui.Text(c, msg).Padding(4, 8).TextColor(t.Tx2).SingleLine()
			if change == nil && view.message != "" || change != nil && change.diffIssue != "" {
				kit.Btn(c, "刷新差异", kit.BtnOpt{Small: true}).OnClick(func() { a.openInlineDiff(tab, view.line) })
			}
			return
		}
		if view.message != "" {
			tab.closeInline()
			return
		}
		change.dv.Theme = a.editorTheme()
		change.dv.Font, change.dv.LineHeight = st.Font, st.LineHeight
		editor.DiffView(c.Key("inline-compare"), change.dv).Grow(1).MinHeight(0).FillWidth()
	})
}
