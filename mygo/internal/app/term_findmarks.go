package app

import "github.com/egoist/mygo/ui"

// termFindMarks 在滚动区域右侧画搜索命中刻度。
func (a *App) termFindMarks(c *ui.Context, tp *termPanel, body ui.Element) {
	if tp.scr == nil || tp.scr.LineCount() < 2 {
		return
	}
	t := a.tk
	height := body.Bounds().H - 12
	total := float32(tp.scr.LineCount()) * termLineH
	if total <= 0 || height <= 0 {
		return
	}
	trackW := float32(3)
	ui.Box(c).Absolute().Right(4).Top(6).Width(trackW).Height(height).
		Background(t.Bd2).Radius(2).PassThrough()
	previous := -1
	for index, h := range tp.find.hits {
		y := float32(h.row) * termLineH
		hh := termLineH
		if hh < 2 {
			hh = 2
		}
		rel := y / total
		top := 6 + rel*height
		col := t.Warn.Alpha(.85)
		current := tp.find.open && index == tp.find.cur
		bucket := int(top)
		if bucket == previous && !current {
			continue
		}
		previous = bucket
		if current {
			col = t.Ac
		}
		ui.Box(c).Absolute().Right(4).Top(top).Width(trackW).Height(hh).Background(col).Radius(1).PassThrough()
	}
}
