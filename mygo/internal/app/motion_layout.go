package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
)

type slotLife struct {
	active bool
	at     time.Time
}

func (a *App) keepWhile(key string, active bool, duration time.Duration) bool {
	if a.slotLife == nil {
		a.slotLife = map[string]*slotLife{}
	}
	slot := a.slotLife[key]
	if slot == nil {
		slot = &slotLife{}
		a.slotLife[key] = slot
	}
	defer func() { slot.active = active }()
	if active {
		return true
	}
	if slot.active {
		slot.at = kit.Now()
	}
	if !slot.at.IsZero() && kit.Since(slot.at) < duration {
		a.frameSoon()
		return true
	}
	return false
}

func (a *App) syncNavSwap() {
	if a.navSwapKey != "" && a.navSwapKey != a.nav {
		a.navSwapAt = kit.Now()
	}
	a.navSwapKey = a.nav
}

func absF(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

func (a *App) sideOpenFactor(panel ui.Element, open bool) float32 {
	target := float32(0)
	if open {
		target = 1
	}
	if !kit.MotionOn() || a.instantLayout() {
		panel.AnimateWith("w", target, time.Millisecond, kit.EaseIO)
		return target
	}
	return clampF(panel.AnimateWith("w", target, kit.DurSlow, kit.EaseIO), 0, 1)
}
