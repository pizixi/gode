package app

import (
	"context"
	"os"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
	"gode/internal/vcs"
	"gode/internal/workspace"
)

type diffLoadTask struct{ cancel context.CancelFunc }

func (tab *ideTab) cancelDiffLoad() {
	if tab.diffLoad != nil {
		tab.diffLoad.cancel()
		tab.diffLoad = nil
	}
}

func (a *App) loadDiff(tab *ideTab, force, refresh bool) {
	tab.cancelDiffLoad()
	ctx, cancel := context.WithCancel(context.Background())
	task := &diffLoadTask{cancel: cancel}
	tab.diffLoad, tab.diffLoadMessage, tab.diffLarge = task, "", false
	src, limit := a.sourceForDiff(tab.dk, tab.path), a.DiffMaxPref()
	if a.diffReadSlots == nil {
		a.diffReadSlots = make(chan struct{}, 2)
	}
	slots := a.diffReadSlots
	started := time.Now()
	a.bg("加载差异", func() func() {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-ctx.Done():
			return nil
		}
		defer diag.SpanSlow("scm", "读取差异两侧", 150*time.Millisecond, "path", src.path)()
		var old, work, label string
		var err error
		var dv *editor.DiffState
		var media *imgDiffState
		large, missing := false, false
		if !force && diskBacked(src.fs, src.path) {
			if st, statErr := os.Stat(src.fs.Abs(src.path)); statErr == nil {
				large = vcs.ExceedsDiffLimit(st.Size(), limit)
			}
		}
		if !large && ctx.Err() == nil {
			old, work, label, missing, err = src.read(ctx)
			if err == nil {
				size := int64(max(len(old), len(work)))
				large = !force && vcs.ExceedsDiffLimit(size, limit)
				if size > workspace.MaxRead {
					err = workspace.ErrTooLarge
				} else if !refresh && !large && ctx.Err() == nil {
					dv, media = makeDiffState(src.path, old, work)
				}
			}
		}
		return func() {
			if tab.diffLoad != task {
				return
			}
			tab.cancelDiffLoad()
			if a.ide.fs != src.fs || a.ide.tab(tab.id) != tab {
				return
			}
			switch {
			case err != nil:
				tab.diffLoadMessage = "无法加载差异：" + friendlyReadErr(err)
				log.Warn("加载差异失败", "path", tab.path, "err", err)
			case large:
				tab.diffLarge = true
				tab.diffLoadMessage = "文件超过设置中的差异大小上限（" + limit + "）。"
			case refresh:
				a.refreshLoadedDiff(tab, old, work, missing)
			case dv != nil:
				tab.dv, tab.imgd, tab.label, tab.dvOld, tab.dvNew = dv, media, label, old, work
				tab.diffWorkMissing = missing
				tab.dv.Editable = tab.dk != dkStaged
				a.configureDiff(tab)
				if a.diffIgnoreWS() && tab.imgd == nil {
					a.applyDiffSource(tab, old, work, missing)
				}
				diag.PerfLog("scm", "打开差异到可显示", "耗时", time.Since(started))
			}
		}
	})
}

func (a *App) refreshLoadedDiff(tab *ideTab, old, work string, missing bool) {
	workChanged := work != tab.dvNew || missing != tab.diffWorkMissing
	if tab.diffBusy || old == tab.dvOld && !workChanged {
		return
	}
	if tab.imgd != nil {
		a.refreshImgDiff(tab, old, work)
		if !tab.imgd.textOK {
			tab.dvOld, tab.dvNew = old, work
			tab.diffWorkMissing = missing
			return
		}
	}
	edited := tab.dk != dkStaged && (tab.dv.New.Modified() || tab.dv.New.String() != normEOL(tab.dvNew))
	if edited {
		if workChanged {
			tab.diffIssue = errDiffDiskChanged.Error()
		}
		if old != tab.dvOld {
			tab.dvOld = old
			tab.dv.Old.Reset(old)
		}
		return
	}
	if tab.diffIssue == errDiffDiskChanged.Error() {
		tab.diffIssue = ""
	}
	a.applyDiffSource(tab, old, work, missing)
}

func (a *App) diffLoadingView(c *ui.Context, tab *ideTab) {
	t := a.tk
	ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, baseName(tab.path)).FontWeight(600)
		if tab.diffLoadMessage == "" {
			ui.Text(c, "正在加载差异…").TextColor(t.Tx3).FontSize(theme.FsCap)
			return
		}
		ui.Text(c, tab.diffLoadMessage).TextColor(t.Tx2)
		label := "重试"
		if tab.diffLarge {
			label = "仍然显示"
		}
		kit.Btn(c, label, kit.BtnOpt{Small: true}).OnClick(func() { a.loadDiff(tab, tab.diffLarge, false) })
	})
}

func (a *App) demoDiffLoad(mode string) {
	if !a.runDemo {
		return
	}
	const p = "src/router.rs"
	tab := &ideTab{id: diffID(dkWork, p), path: p, dk: dkWork, diff: true}
	switch mode {
	case "large":
		tab.diffLarge, tab.diffLoadMessage = true, "文件超过设置中的差异大小上限（512 KB）。"
	case "error":
		tab.diffLoadMessage = "无法加载差异：无法读取文件"
	}
	a.ide.addTab(tab)
}
