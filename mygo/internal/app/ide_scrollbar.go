package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/kit"
)

func (a *App) editorScrollbarStyle(width float32) ui.ScrollbarStyle {
	ink := a.tk.Tx1
	return ui.ScrollbarStyle{
		TrackWidth: width, ThumbWidth: width, MinLength: 20, Square: true, Flush: true,
		Thumb: ink.Alpha(.18), Hover: ink.Alpha(.29), Active: ink.Alpha(.40),
	}
}

// editorScrollbar 与 MyGo 的纵向行程一致。允许滚过末尾时，末行可以到达视口顶部。
func (a *App) editorScrollbar(st *editor.State) ui.Scrollbar {
	view := float32(st.ViewportHeight())
	content := float32(st.LineTop(st.Buffer.LineCount()))
	if !st.NoScrollPastEnd {
		row := float32(st.LineTop(1))
		if st.SoftWrap && view > 0 {
			// 逻辑行可能折成多行，用已经排版的可见行量一行的高度。
			first, _ := st.VisibleLines()
			if caret, ok := st.Rect(st.Buffer.Offset(editor.Pos{Line: first})); ok {
				row = caret.H
			}
		}
		content = max(0, content-row) + view
	}
	return ui.Scrollbar{
		Box: ui.Rect{W: mmRulW, H: view}, Style: a.editorScrollbarStyle(mmRulW),
		View: view, Content: content, Offset: float32(st.ScrollY()),
	}
}

func (a *App) mmGitColor(kind byte) ui.Color {
	switch kind {
	case '~':
		return a.tk.Info
	case '-':
		return a.tk.Err
	default:
		return a.tk.Ok
	}
}

// 刻度与滑块按同一段可滚动内容定位。折叠和软换行后按排版位置计算。
func (a *App) drawEditorMarks(p *ui.Painter, tb *ideTab, bar ui.Scrollbar, git map[int]byte, found, words []int) {
	r := bar.Box
	if !bar.Scrolls() || r.H <= 0 {
		return
	}
	st := tb.st
	row := float32(st.LineTop(1))
	n := tb.buf.LineCount()
	uniform := !st.SoftWrap && row*float32(n) == float32(st.LineTop(n))
	position := func(line int) float32 {
		y := float32(line) * row
		if !uniform {
			y = float32(st.LineTop(line))
		}
		return y / bar.Content * r.H
	}
	tick := func(y, left, width, height float32, color ui.Color) {
		y = min(y, max(0, r.H-height))
		p.Fill(ui.Rect{X: r.X + r.W - mmRulW + left, Y: r.Y + y, W: width, H: height}, color, 0)
	}
	for line, kind := range git {
		tick(position(line), 0, 3, 3, a.mmGitColor(kind))
	}
	lines, color := words, a.tk.Info.Alpha(.55)
	if len(found) > 0 {
		lines, color = found, a.tk.Warn
	}
	last := float32(-3)
	for _, line := range lines {
		if y := position(line); y-last >= 2 {
			tick(y, 4, 5, 3, color)
			last = y
		}
	}
	for _, d := range st.Diagnostics() {
		tick(position(tb.buf.Pos(d.Start).Line), 10, 4, 3, st.Theme.SeverityColor(d.Severity))
	}
	tick(position(st.CursorPos().Line), 0, mmRulW, 2, a.tk.Tx2)
}

// 按下时确定拖动的是地图还是标尺，移出原区域后仍沿用抓取点。
type mmPointer struct {
	dragging bool
	ruler    bool
	grab     float32
	mapStart mmGeom
	onBar    bool
}

func (p *mmPointer) input(a *App, tb *ideTab, mapWidth float32, ev ui.InputEvent) bool {
	st := tb.st
	switch ev.Kind {
	case ui.InputScroll:
		if ev.DY == 0 || ev.Mods&ui.Shift != 0 {
			return false
		}
		before := st.ScrollY()
		st.SetScrollY(before + float64(ev.DY))
		return st.ScrollY() != before
	case ui.InputPointerUp:
		if ev.Button != 0 || !p.dragging {
			return false
		}
		p.dragging = false
		return true
	case ui.InputPointerDown:
		if ev.Button != 0 || st.ViewportHeight() <= 0 {
			return false
		}
		bar := a.editorScrollbar(st)
		if !bar.Scrolls() {
			return false
		}
		p.dragging, p.ruler = true, ev.X >= mapWidth
		if !p.ruler {
			p.grabMap(tb, bar, ev.Y-mmPad)
			return true
		}
		top, length := bar.Thumb()
		p.grab = ev.Y - top
		if p.grab < 0 || p.grab > length {
			p.grab = length / 2
			st.SetScrollY(float64(bar.OffsetAt(ev.Y - p.grab)))
		}
		return true
	case ui.InputPointerMove:
		if !p.dragging {
			return false
		}
		bar := a.editorScrollbar(st)
		if p.ruler {
			st.SetScrollY(float64(bar.OffsetAt(ev.Y - p.grab)))
		} else {
			st.SetScrollY(float64(p.mapStart.scrollFor(ev.Y-mmPad-p.grab, bar.Content, bar.View)))
		}
		return true
	}
	return false
}

func (p *mmPointer) grabMap(tb *ideTab, bar ui.Scrollbar, y float32) {
	st := tb.st
	n := tb.buf.LineCount()
	g := mmGeometry(st, n, bar)
	if y < g.top || y > g.top+g.h {
		line := max(0, int((y+g.off)/mmRowH))
		if line >= n {
			st.SetScrollY(float64(bar.Content - bar.View))
		} else {
			if query, _ := tb.findQuery(); query != "" {
				unfoldLineForNav(tb, line)
			}
			st.SetScrollY(st.LineTop(line) - float64(bar.View)/2)
		}
	}
	// 折叠或换行会改变视口覆盖的行数，用按下时的行程避免拖动中跳位。
	p.mapStart = g
	p.grab = y - float32(st.ScrollY())/(bar.Content-bar.View)*(g.visH-g.h)
}

func (a *App) showEditorScrollbar(c *ui.Context, tb *ideTab, pointer *mmPointer, onBar bool) bool {
	now := a.now()
	y := tb.st.ScrollY()
	if tb.mmInit && y != tb.mmY || pointer.onBar && !onBar {
		tb.mmAt = now
	}
	tb.mmY, tb.mmInit, pointer.onBar = y, true, onBar
	if onBar || tb.st.KeepScrollbars {
		return true
	}
	if tb.mmAt.IsZero() || kit.ScrollbarMode() != kit.ScrollbarAutoHide {
		return false
	}
	remaining := tb.mmAt.Add(mmThumbIdle).Sub(now)
	if remaining > 0 {
		c.After(remaining)
	}
	return remaining > 0
}
