package app

import (
	"maps"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

type untitledExit struct {
	key  string
	done func()
}

const untitledExitError = "未能保留草稿。请检查应用数据目录是否可写。"

func (a *App) canRestoreUntitled() bool {
	return a.RestoreEnabled() && a.sessions.writer.path != ""
}

func (a *App) confirmWindowExit(action, verb string, onlyUntitled bool, done func()) {
	if a.pd.exitDraft != nil && a.pd.open {
		return
	}
	closing := a.allFileTabs()
	if slices.ContainsFunc(closing, (*ideTab).savingUntitled) {
		a.toast = "正在保存未命名文件，请稍候"
		return
	}
	var keep map[*ideTab]bool
	if a.canRestoreUntitled() {
		keep = a.recoverableUntitled()
	}
	closing = slices.DeleteFunc(closing, func(tab *ideTab) bool { return keep[tab] || onlyUntitled && !tab.isUntitled() })
	a.confirmLeaving(action, verb, closing, func() {
		if len(keep) == 0 {
			done()
			return
		}
		restoreLog.Info("关闭前保留未命名草稿", "数量", len(keep))
		exit := &untitledExit{key: a.runtimeKey(), done: done}
		a.pd = projDlg{kind: "exit-drafts", open: true, exitDraft: exit}
		a.saveExitDrafts(exit)
	})
}

func (a *App) saveExitDrafts(exit *untitledExit) {
	a.pd.err = ""
	if a.runDemo {
		return
	}
	if exit.key != a.runtimeKey() || !a.canRestoreUntitled() {
		a.closeProjDlg()
		a.toast = "项目或恢复设置已变更，请重新关闭"
		return
	}
	a.rememberProjectRuntime()
	sessions := &a.sessions
	rev, disk := sessions.rev, sessions.disk
	disk.Projects = maps.Clone(disk.Projects)
	a.bg("退出前保留未命名草稿", func() func() {
		err := sessions.writer.write(rev, disk)
		return func() {
			if err == nil {
				sessions.saved, sessions.retryAt = max(sessions.saved, rev), time.Time{}
			}
			if a.pd.exitDraft != exit || !a.pd.open {
				return
			}
			if err != nil {
				a.pd.err = untitledExitError
				return
			}
			if exit.key != a.runtimeKey() || !a.canRestoreUntitled() {
				a.closeProjDlg()
				a.toast = "项目或恢复设置已变更，请重新关闭"
				return
			}
			a.rememberProjectRuntime()
			if sessions.rev != rev {
				a.saveExitDrafts(exit)
				return
			}
			a.closeProjDlg()
			exit.done()
		}
	})
}

func (a *App) untitledExitDialog(c *ui.Context) {
	a.dlgFrame(c, "exit-drafts", 420, "保留未命名草稿", func() {
		if a.pd.err == "" {
			ui.Text(c, "正在保存到本机，下次打开可继续编辑…").TextColor(a.tk.Tx2).FontSize(theme.FsBody)
		} else {
			a.dlgMsg(c)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Margin(10, 0, 0, 0).Children(func() {
			kit.Btn(c, "取消退出", kit.BtnOpt{Variant: kit.BtnGhost}).OnClick(a.cancelProjDlg)
			if a.pd.err != "" {
				exit := a.pd.exitDraft
				kit.Btn(c, "重试保存", kit.BtnOpt{Variant: kit.BtnPri}).OnClick(func() { a.saveExitDrafts(exit) })
			}
		})
	})
}
