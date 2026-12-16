package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/demo"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
)

type historyList struct {
	path              string
	entries           []historyEntry
	revision, request uint64
	busy, failed      bool
}

func (a *App) loadHistoryList(path string) *historyList {
	d, h := a.ide, a.history
	list := &historyList{path: path}
	d.historyList = list
	if h == nil {
		if a.runDemo && !diskBacked(d.fs, path) {
			if _, ok := demo.HeadOf(path); ok {
				list.entries = []historyEntry{{source: "演示 · 保存前", when: a.now().Add(-time.Hour), file: "demo"}}
			}
		}
		return list
	}
	list.revision, list.busy = h.revision.Load(), true
	name := d.fs.Abs(path)
	a.bg("读取本地历史", func() func() {
		defer diag.SpanSlow("history", "读取本地历史", 100*time.Millisecond)()
		entries, err := h.list(name)
		if err != nil {
			diag.L("history").Warn("读取本地历史失败", "err", err)
		}
		return func() {
			if d.historyList == list {
				list.entries, list.busy, list.failed = entries, false, err != nil
			}
		}
	})
	return list
}

func (a *App) localHistoryRows(c *ui.Context, path string) {
	d := a.ide
	list := d.historyList
	if list == nil || list.path != path || !list.busy && a.history != nil && list.revision != a.history.revision.Load() {
		list = a.loadHistoryList(path)
		d.tlIx = -1
	}
	if list.busy || list.failed || len(list.entries) == 0 {
		hint := "暂无本地历史"
		if list.busy {
			hint = "正在读取本地历史…"
		} else if list.failed {
			hint = "读取失败，请刷新重试"
		}
		ui.Text(c, hint).FontSize(theme.FsCap).TextColor(a.tk.Tx3).Margin(2, 8, 6, 28)
		return
	}
	for i, entry := range list.entries {
		ui.Row(c).Key(entry.file).Height(theme.Px(28)).Gap(4).AlignItems(ui.Center).Children(func() {
			row := kit.RowEl(c, i == d.tlIx).Grow(1).MinWidth(0).Gap(6).Tooltip("与当前文件比较")
			row.Children(func() {
				ui.Text(c, entry.when.Format("01-02 15:04:05")).FontSize(theme.FsCap).TextColor(a.tk.Tx3).SingleLine()
				ui.Text(c, entry.source).SingleLine().Grow(1).MinWidth(0).FontSize(theme.FsCap)
			})
			if row.Clicked() {
				d.tlIx = i
				a.openHistoryEntry(list, entry, false)
			}
			kit.Ib(c, "rewind", kit.IbOpt{Small: true, Tip: "恢复到编辑器"}).OnClick(func() { a.openHistoryEntry(list, entry, true) })
		})
	}
}

func (a *App) openHistoryEntry(list *historyList, entry historyEntry, restore bool) {
	d, h, p := a.ide, a.history, list.path
	tab := d.tab(p)
	if tab == nil || tab.buf == nil || restore && tab.diskRO {
		a.toast = "请先打开可编辑的原文件"
		return
	}
	list.request++
	id, buf, text := list.request, tab.buf, tab.buf.Snapshot()
	current := func() bool {
		return a.ide == d && d.historyList == list && list.request == id && d.tab(p) == tab && tab.buf == buf && buf.Version() == text.Version() && a.timelineSubject() == p
	}
	a.bg("预览本地历史", func() func() {
		defer diag.SpanSlow("history", "预览本地历史", 100*time.Millisecond)()
		var before, after string
		var err error
		if h == nil {
			before, _ = demo.HeadOf(p)
		} else {
			before, err = h.read(entry)
		}
		if !restore {
			after = text.String()
		}
		return func() {
			if !current() {
				return
			}
			if err != nil {
				list.failed = true
				diag.L("history").Warn("历史版本不可用", "err", err)
				return
			}
			if !restore {
				tab.preview = false
				a.finishTimelineDiff(entry.file, "", p, before, after, entry.when.Format("01-02 15:04:05")+" ↔ 当前文件", false)
				return
			}
			a.confirmDlg("恢复此版本？", entry.when.Format("2006-01-02 15:04:05")+" · "+p+"\n将本地历史放入编辑器，可撤销。", "恢复到编辑器", false, func() {
				if !current() || tab.diskRO || tab.encodingBusy || d.replaceWriteBusy(p) {
					a.toast = "文件已变化，请重新选择历史版本"
					return
				}
				d.focusFile(p, true)
				setKeepCursor(tab, before)
				a.focusEditor = tab
				diag.L("history").Info("恢复本地历史", "path", p)
			})
		}
	})
}
