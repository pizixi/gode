package kit

import (
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// 滚动条显示策略(与设置 appearance.scrollbar 分段一致)。
const (
	ScrollbarFollowSystem = 0 // 沿用 MyGo 默认:鼠标在内容区上就显示
	ScrollbarAutoHide     = 1 // 滚动 / 拖动 / 靠近滚动条时显示,静止约 3 秒后隐藏
	ScrollbarAlways       = 2
)

// scrollIdle 是静止多久后隐藏滚动条(对标 macOS 触控板 overlay 滚动条、VS Code)。
const scrollIdle = 3 * time.Second

var (
	scrollMu   sync.Mutex
	scrollMode = ScrollbarAutoHide
)

type scrollSlot struct {
	hideAt  time.Time
	edge    bool
	seen    bool
	offsetX float32
	offsetY float32
}

// SetScrollbarMode 设置全局滚动条策略(设置页保存后调用)。
func SetScrollbarMode(mode int) {
	scrollMu.Lock()
	scrollMode = mode
	scrollMu.Unlock()
}

// ScrollbarMode 返回当前滚动条策略。
func ScrollbarMode() int {
	scrollMu.Lock()
	defer scrollMu.Unlock()
	return scrollMode
}

func scrollSlotFor(el ui.Element) *scrollSlot {
	return ui.Local(el, "gode-scrollbar", func() scrollSlot { return scrollSlot{} })
}

func (slot *scrollSlot) visibility(now time.Time, st *ui.ScrollState, onBar bool) (bool, time.Duration) {
	active := slot.edge && !onBar
	slot.edge = onBar
	if st != nil {
		active = active || slot.seen && (st.X != slot.offsetX || st.Y != slot.offsetY)
		slot.offsetX, slot.offsetY, slot.seen = st.X, st.Y, true
	}
	if onBar {
		return true, 0
	}
	if active {
		slot.hideAt = now.Add(scrollIdle)
	}
	remaining := max(slot.hideAt.Sub(now), 0)
	return remaining > 0, remaining
}

func scrollOnBar(ctx *ui.Context, el ui.Element, horiz, vert bool) bool {
	if !el.Hovered() {
		return false
	}
	left, top, ok := el.PointerPosition()
	bounds := el.Bounds()
	if !ok || bounds.W <= 0 || bounds.H <= 0 || left < 0 || left > bounds.W || top < 0 || top > bounds.H {
		return false
	}
	style := ctx.Theme()
	width := style.ScrollbarStyle.Resolve(style).TrackWidth
	if width <= 0 {
		width = style.ScrollbarWidth + 6
	}
	return vert && left >= bounds.W-width || horiz && top >= bounds.H-width
}

// applyScrollPolicy 按全局策略给滚动容器挂上滚动条显示规则,并记录活动:
// 自动隐藏 = 活动期间常驻(KeepScrollbars),静止满 3 秒后整条隐藏(Scrollbars(false));
// 没有标识的滚动区没法记时,沿用框架默认(悬停显示)。
func applyScrollPolicy(ctx *ui.Context, el ui.Element, tracked bool, st *ui.ScrollState, horiz, vert bool) ui.Element {
	switch ScrollbarMode() {
	case ScrollbarAlways:
		return el.KeepScrollbars(true)
	case ScrollbarAutoHide:
		if !tracked {
			return el
		}
		slot := scrollSlotFor(el)
		if slot == nil {
			return el
		}
		shown, remaining := slot.visibility(ctx.Now(), st, scrollOnBar(ctx, el, horiz, vert))
		if remaining > 0 {
			ctx.After(remaining)
		}
		if shown {
			return el.KeepScrollbars(true)
		}
		return el.Scrollbars(false)
	}
	return el
}
