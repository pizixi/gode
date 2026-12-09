package app

import (
	"slices"
	"sync/atomic"

	"github.com/egoist/mygo"
)

var appQuitting atomic.Bool

func SetQuitting(value bool) { appQuitting.Store(value) }

func (a *App) ensureWindowCloseHook() {
	if a.win == nil {
		return
	}
	a.win.OnClose(func(event *mygo.CloseEvent) {
		if appQuitting.Load() {
			return
		}
		if a.pd.leave != nil && a.pd.leave.running {
			event.PreventDefault()
			return
		}
		if a.pd.exitDraft != nil && a.pd.open {
			event.PreventDefault()
			return
		}
		if !a.secondary && a.CloseHides() {
			event.PreventDefault()
			a.win.Hide()
			log.Info("隐藏编辑器窗口")
			return
		}
		if slices.ContainsFunc(a.allFileTabs(), func(tab *ideTab) bool {
			return tab != nil && tab.hasEdits() || a.untitledNeedsExit(tab)
		}) {
			event.PreventDefault()
			a.confirmCloseWindow(a.win.Destroy)
			a.redraw()
		}
	})
}

func (a *App) confirmCloseWindow(closeWindow func()) {
	a.confirmWindowExit("关闭窗口", "关闭", false, func() {
		a.drafts.discard = true
		closeWindow()
	})
}

func (a *App) untitledNeedsExit(tab *ideTab) bool {
	return tab.isUntitled() && (tab.hasEdits() || tab.savingUntitled() || a.canRestoreUntitled())
}

func (a *App) PrepareQuit(event *mygo.QuitEvent) bool {
	if event.SessionEnding || a.quitApproved {
		a.quitApproved = false
		return true
	}
	if !slices.ContainsFunc(a.allFileTabs(), a.untitledNeedsExit) {
		return true
	}
	event.PreventDefault()
	a.confirmWindowExit("退出应用", "退出", true, func() {
		a.quitApproved = true
		mygo.App.Quit()
	})
	a.redraw()
	return false
}
