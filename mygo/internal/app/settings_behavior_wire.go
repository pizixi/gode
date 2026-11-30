package app

import (
	"sync/atomic"

	"github.com/egoist/mygo"
)

var appQuitting atomic.Bool

func SetQuitting(value bool) { appQuitting.Store(value) }

func (a *App) ensureWindowCloseHook() {
	if a.win == nil || a.secondary {
		return
	}
	a.win.OnClose(func(event *mygo.CloseEvent) {
		if !appQuitting.Load() && a.CloseHides() {
			event.PreventDefault()
			a.win.Hide()
			log.Info("隐藏编辑器窗口")
		}
	})
}
