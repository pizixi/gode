package app

// ───────── 设置页内容列宽 ─────────

const (
	pSetWidth    = "appearance.setWidth"
	setWidthFull = 4
)

var setWidthTiers = []float32{620, 760, 900, 1080}

// settingsContentWidth 设置主栏目标宽度;窄窗返回 0 表示 Grow。
func (a *App) settingsContentWidth() float32 {
	if a == nil || a.settingsNarrow() {
		return 0
	}
	if a.prefs == nil {
		return setWidthTiers[1]
	}
	idx := clampInt(a.prefs.Int(pSetWidth, 1), 0, setWidthFull)
	if idx == setWidthFull {
		// 占满:主区减左右 padding(18+28) 与导航
		w := a.winW - 196 - 46
		if w < setWidthTiers[0] {
			return setWidthTiers[0]
		}
		return w
	}
	return setWidthTiers[idx]
}

func clampInt(v, lo, hi int) int {
	return min(max(v, lo), hi)
}
