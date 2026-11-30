package app

import "gode/internal/diag"

const (
	bpMid      = 900
	bpNarrow   = 720
	fitHyst    = 24
	palHidePrv = 820
	palNarrow  = 520
)

var respLog = diag.L("resp")

type autoFit struct {
	w    float32
	side bool
}

func (a *App) useSideDrawer() bool { return a.winW > 0 && a.winW < bpNarrow }
func (a *App) compactTitle() bool  { return a.winW > 0 && a.winW < bpMid }

func (a *App) fitPanels() {
	if a.winW <= 0 {
		return
	}
	fit := &a.fit
	previous := fit.w
	fit.w = a.winW
	if fit.side && a.sideOpen {
		fit.side = false
	}
	switch {
	case a.useSideDrawer() && a.sideOpen && (previous == 0 || previous >= bpNarrow):
		a.sideOpen, fit.side = false, true
		respLog.Info("窗口变窄:导航抽屉收起", "w", a.winW)
	case a.winW >= bpNarrow+fitHyst && fit.side:
		a.sideOpen, fit.side = true, false
		respLog.Info("窗口变宽:恢复导航栏", "w", a.winW)
	}
}
