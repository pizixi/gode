package app

import "github.com/egoist/mygo/ui"

// termFindMarks 在滚动区域右侧画搜索命中刻度。
func (a *App) termFindMarks(c *ui.Context, tp *termPanel, body ui.Element) {
	if tp.scr == nil || len(tp.scr.Lines) < 2 {
		return
	}
	t := a.tk
	height := body.Bounds().H - 12
	total := float32(len(tp.scr.Lines)) * termLineH
	if total <= 0 || height <= 0 {
		return
	}
	trackW := float32(3)
	ui.Box(c).Absolute().Right(4).Top(6).Width(trackW).Height(height).
		Background(t.Bd2).Radius(2).PassThrough()
	for _, h := range tp.find.hits {
		y := float32(h.row) * termLineH
		hh := termLineH
		if hh < 2 {
			hh = 2
		}
		rel := y / total
		top := 6 + rel*height
		col := t.Warn.Alpha(.85)
		if tp.find.open && tp.find.cur < len(tp.find.hits) {
			cur := tp.find.hits[tp.find.cur]
			if cur.row == h.row && cur.c0 == h.c0 {
				col = t.Ac
			}
		}
		ui.Box(c).Absolute().Right(4).Top(top).Width(trackW).Height(hh).Background(col).Radius(1).PassThrough()
	}
}
