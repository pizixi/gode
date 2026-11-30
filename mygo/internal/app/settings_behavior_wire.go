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
		if !a.secondary && a.CloseHides() {
			event.PreventDefault()
			a.win.Hide()
			log.Info("隐藏编辑器窗口")
			return
		}
		for _, tab := range a.allFileTabs() {
			if tab != nil && (tab.dirty() || tab.diff && tab.dv != nil && tab.dv.Editable && tab.dv.New.Modified()) {
				event.PreventDefault()
				a.confirmCloseWindow(a.win.Destroy)
				a.redraw()
				return
			}
		}
	})
}

func (a *App) confirmCloseWindow(closeWindow func()) {
	a.confirmDlg("不保存就关闭窗口?", "这个窗口里有未保存的修改，关闭后这些修改会丢失。", "不保存并关闭", true, closeWindow)
}
