package app

import (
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
		if !a.secondary && a.CloseHides() {
			event.PreventDefault()
			a.win.Hide()
			log.Info("隐藏编辑器窗口")
			return
		}
		for _, tab := range a.allFileTabs() {
			if tab != nil && tab.hasEdits() {
				event.PreventDefault()
				a.confirmCloseWindow(a.win.Destroy)
				a.redraw()
				return
			}
		}
	})
}

func (a *App) confirmCloseWindow(closeWindow func()) {
	a.confirmLeaving("关闭窗口", "关闭", a.allFileTabs(), func() {
		a.drafts.discard = true
		closeWindow()
	})
}
