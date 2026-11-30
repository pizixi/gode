package app

import (
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/egoist/mygo/ui"
)

func (a *App) termPointerInput(tp *termPanel, ev ui.InputEvent) bool {
	if ev.Kind == ui.InputPointerUp {
		return a.termPointerToMouse(tp, ev)
	}
	if ev.Kind != ui.InputScroll && tp.overlayHit(ev.X, ev.Y) {
		return false
	}
	switch ev.Kind {
	case ui.InputScroll:
		if !tp.sel.drag && (a.termPointerWheel(tp, ev) || a.termAlternateWheel(tp, ev)) {
			return true
		}
		if delta := a.termScrollDelta(ev); delta != 0 && tp.st.MaxY > 0 {
			tp.scrollBy(delta)
			if tp.sel.drag {
				a.extendTermSelection(tp, ev.X, ev.Y)
			}
			return true
		}
	case ui.InputPointerDown:
		if a.termPointerToMouse(tp, ev) {
			tp.focusIt = true
			return true
		}
		if ev.Button == 1 && tp.t != nil && a.termRightClickPastes() {
			a.termPasteReq = true
			tp.focusIt = true
			return true
		}
		if ev.Button != 0 {
			return false
		}
		tp.focusIt = true
		point := a.termCell(tp, ev.X, ev.Y)
		if ev.X < padXTerm && tp.scr != nil {
			if deco := a.rowDeco(tp, point.row, tp.scr.Cols); deco.cmdCopy != nil {
				deco.cmdCopy()
				return true
			}
		}
		if a.termLinkModHeld(ev.Mods) {
			if link := a.linkAt(tp, point); link != nil {
				a.openLink(link)
				return true
			}
		}
		tp.selFresh = true
		tp.drag = termDrag{before: tp.sel}
		switch {
		case ev.Clicks >= 3:
			tp.selectLine(point)
		case ev.Clicks == 2:
			tp.wordAt(point)
		default:
			tp.sel = termSel{a: point, b: point, drag: true}
		}
		return true
	case ui.InputPointerMove:
		if a.termPointerToMouse(tp, ev) {
			return true
		}
		point := a.termCell(tp, ev.X, ev.Y)
		tp.hover, tp.hoverOn, tp.hoverMods = point, true, ev.Mods
		tp.link = nil
		if a.termLinkModHeld(ev.Mods) {
			tp.link = a.linkAt(tp, point)
		}
	}
	return false
}

func (tp *termPanel) reportsMouse(mods ui.Modifiers) bool {
	return tp.t != nil && tp.scr != nil && tp.t.MouseTracking() &&
		mods&(ui.Shift|ui.Alt) == 0 && tp.scrollY() >= tp.st.MaxY
}

func termMouseButton(button int) uv.MouseButton {
	switch button {
	case 0:
		return uv.MouseLeft
	case 1:
		return uv.MouseRight
	case 2:
		return uv.MouseMiddle
	}
	return uv.MouseNone
}

func (a *App) termMousePosition(tp *termPanel, ev ui.InputEvent, button uv.MouseButton) uv.Mouse {
	point := a.termCell(tp, ev.X, ev.Y)
	return uv.Mouse{X: point.col, Y: max(0, point.row-tp.scr.ScreenTop), Button: button, Mod: termMods(ev.Mods)}
}

// termPointerToMouse 在鼠标上报模式下把指针事件编码给程序;Shift / Alt 和历史区保留本地鼠标操作。
func (a *App) termPointerToMouse(tp *termPanel, ev ui.InputEvent) bool {
	button := termMouseButton(ev.Button)
	if ev.Kind == ui.InputPointerUp {
		pressed := tp.mouseDown
		if button == uv.MouseNone || pressed.Button != button {
			return false
		}
		tp.mouseDown = uv.Mouse{}
		if tp.t != nil && tp.scr != nil && tp.t.MouseTracking() {
			if !ev.Canceled {
				pressed = a.termMousePosition(tp, ev, button)
			}
			tp.t.SendMouse(uv.MouseReleaseEvent(pressed))
		}
		return true
	}
	if !tp.reportsMouse(ev.Mods) {
		return false
	}
	position := a.termMousePosition(tp, ev, button)
	switch ev.Kind {
	case ui.InputPointerDown:
		if button != uv.MouseLeft && button != uv.MouseMiddle {
			return false
		}
		tp.mouseDown = position
		tp.t.SendMouse(uv.MouseClickEvent(position))
	case ui.InputPointerMove:
		if button != uv.MouseNone {
			if tp.mouseDown.Button != button {
				return false
			}
			tp.mouseDown = position
		}
		tp.t.SendMouse(uv.MouseMotionEvent(position))
	default:
		return false
	}
	return true
}

// termPointerWheel 在鼠标跟踪开启时把滚轮编成 SGR 滚轮事件。
func (a *App) termPointerWheel(tp *termPanel, ev ui.InputEvent) bool {
	if !tp.reportsMouse(ev.Mods) || ev.DX == 0 && ev.DY == 0 {
		return false
	}
	btn := uv.MouseWheelUp
	if ev.DY > 0 {
		btn = uv.MouseWheelDown
	} else if ev.DY == 0 && ev.DX > 0 {
		btn = uv.MouseWheelRight
	} else if ev.DY == 0 && ev.DX < 0 {
		btn = uv.MouseWheelLeft
	}
	tp.t.SendMouse(uv.MouseWheelEvent(a.termMousePosition(tp, ev, btn)))
	return true
}

func (a *App) termAlternateWheel(tp *termPanel, ev ui.InputEvent) bool {
	if tp.t == nil || tp.scr == nil || !tp.scr.Alt || ev.DY == 0 || ev.Mods&(ui.Shift|ui.Alt) != 0 {
		return false
	}
	lines := int(a.termScrollDelta(ev) / termLineH)
	if ev.DY < 0 {
		lines = min(-1, lines)
	} else {
		lines = max(1, lines)
	}
	return tp.t.ScrollAlternate(lines)
}
