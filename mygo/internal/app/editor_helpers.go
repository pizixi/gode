package app

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/mdcompat"
)

const monoLH = 11.5 * 1.6

func baseName(path string) string { return filepath.Base(path) }

func clamp(value, lo, hi float32) float32 { return min(max(value, lo), hi) }

func (a *App) frameSoon() {
	if a.win != nil || a.driveFrames {
		a.svc.Invalidate()
	}
}

func (a *App) redrawSoon() {
	win := a.win
	if win == nil || a.redrawPending {
		return
	}
	a.redrawPending = true
	time.AfterFunc(300*time.Millisecond, func() { win.Update(func() { a.redrawPending = false }) })
}

func (a *App) box(c *ui.Context) ui.Element {
	t := a.tk
	box := ui.Column(c).Background(t.Raised).Radius(t.RMd()).Border(1, t.Bd1)
	for _, shade := range t.Shadow1() {
		box.Shadow(shade.X, shade.Y, shade.Blur, shade.Spread, shade.Color)
	}
	return box
}

func padCode(src string) string {
	src = mdcompat.Prepare(src)
	const thin = "\u2009"
	var text strings.Builder
	fenced := false
	for _, line := range strings.SplitAfter(src, "\n") {
		if strings.HasPrefix(strings.TrimLeft(line, " "), "```") {
			fenced = !fenced
			text.WriteString(line)
			continue
		}
		if fenced || !strings.Contains(line, "`") {
			text.WriteString(line)
			continue
		}
		inside := false
		for _, char := range line {
			if char == '`' {
				if !inside {
					text.WriteString("`" + thin)
				} else {
					text.WriteString(thin + "`")
				}
				inside = !inside
				continue
			}
			text.WriteRune(char)
		}
	}
	return text.String()
}

func clipMiddle(text string, width float32, measure func(string) float32) string {
	if measure(text) <= width {
		return text
	}
	letters := []rune(text)
	head, tail := letters[:(len(letters)+1)/2], letters[(len(letters)+1)/2:]
	for len(head)+len(tail) > 4 && measure(string(head)+"…"+string(tail)) > width {
		if len(head) > len(tail) {
			head = head[:len(head)-1]
		} else {
			tail = tail[1:]
		}
	}
	return string(head) + "…" + string(tail)
}
