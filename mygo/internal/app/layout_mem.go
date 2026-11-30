package app

import "time"

const layoutPref = "layout.memIDE"

func (a *App) loadLayMemFromPrefs() {
	if !a.RestoreEnabled() {
		return
	}
	bits := a.prefs.Int(layoutPref, 4)
	a.ide.bottomOpen, a.sideOpen = bits&2 != 0, bits&4 != 0
}

func (a *App) saveLayMemToPrefs() {
	if !a.RestoreEnabled() {
		return
	}
	bits := 0
	if a.ide.bottomOpen {
		bits |= 2
	}
	if a.sideOpen || a.fit.side {
		bits |= 4
	}
	if bits != a.prefs.Int(layoutPref, 4) {
		a.prefs.Set(layoutPref, bits)
	}
}

func (a *App) autoPersist() {
	if !a.RestoreEnabled() {
		return
	}
	a.saveLayMemToPrefs()
	now := a.now()
	if now.Sub(a.autoRtAt) < 1500*time.Millisecond {
		return
	}
	sig := a.runtimeSig()
	if sig != a.autoRtSig {
		a.autoRtSig, a.autoRtAt = sig, now
		a.SaveRuntimeState()
	}
}
