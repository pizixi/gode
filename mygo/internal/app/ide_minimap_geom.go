package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// 迷你地图的几何,按 VS Code / Monaco 的做法:
//   - 地图按固定行高(mmRowH)把整篇画出来,内容总高 hc = 行数 × 行高;
//   - 内容比框矮:不滚动,滑块按行位置直接落在内容上;
//   - 内容比框高:按滚动比例定位滑块，再把当前视口的首行移到滑块处；
//   - 滑块高度 = 视口覆盖的行数 × 行高(软换行时按「可见行」折算,不是按像素比例)。
//
// 拖动时按抓取偏移反算滚动比例，点击缩略代码时按行定位。
//
// @author ixxxxoooo

const mmPad = 4 // 地图内容距框顶的留白

// mmGeom 是某一帧迷你地图的几何(坐标都是框内、已去掉 mmPad 的内容坐标)。
type mmGeom struct {
	hc   float32 // 整篇内容的总高 = 行数 × 行高
	visH float32 // 地图可用高度 = min(内容总高, 框高 − 留白)
	off  float32 // 内容整体上移的距离(内容比框高时随滚动比例变化)
	f    float32 // 编辑器滚动比例 0..1
	top  float32 // 滑块顶
	h    float32 // 滑块高
}

func mmClamp01(v float32) float32 { return min(max(v, 0), 1) }

// mmLayout 由编辑器的滚动状态算出地图几何(纯函数,便于测试)。
// 参数:n 行数;boxH 地图框高;scroll / view / total 编辑器滚动位置 / 视口高 / 内容总高(像素);
// l0 / l1 视口上下沿对应的行号(可带小数,软换行时是折算后的行位置)。
func mmLayout(n, boxH, scroll, view, total, l0, l1 float32) mmGeom {
	g := mmGeom{hc: mmRowH * n}
	g.visH = min(g.hc, max(boxH-mmPad, 0))
	if span := total - view; span > 0 {
		g.f = mmClamp01(scroll / span)
	}
	g.h = min(max((l1-l0)*mmRowH, 8), g.visH)
	travel := g.visH - g.h
	g.off = min(max(l0*mmRowH-g.f*travel, 0), g.hc-g.visH)
	g.top = min(max(l0*mmRowH-g.off, 0), travel)
	return g
}

// scrollFor 由滑块顶的位置反算编辑器应滚到哪(像素);滑块没有可动范围时返回 0。
func (g mmGeom) scrollFor(top, total, view float32) float32 {
	travel := g.visH - g.h
	if travel <= 0 || total <= view {
		return 0
	}
	return mmClamp01(top/travel) * (total - view)
}

// mmLineAt 把编辑器内容坐标 y(像素)换成行位置(带小数):在第几行的几分之几。
// 折叠行不占高度,二分找「顶边不超过 y 的最后一行」。
func mmLineAt(st *editor.State, n int, y float64) float32 {
	if n <= 0 || y <= 0 {
		return 0
	}
	if y >= st.LineTop(n) {
		return float32(n)
	}
	lo, hi := 0, n-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if st.LineTop(mid) <= y {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	top, next := st.LineTop(lo), st.LineTop(lo+1)
	if next <= top {
		return float32(lo)
	}
	return float32(lo) + float32((y-top)/(next-top))
}

// mmGeometry 把标尺在末行后的留白也折成地图行数，拖到文末时两边一起到底。
func mmGeometry(st *editor.State, n int, bar ui.Scrollbar) mmGeom {
	scroll := st.ScrollY()
	first := mmLineAt(st, n, scroll)
	last := mmLineAt(st, n, scroll+float64(bar.View))
	lines := float32(n)
	end := float32(st.LineTop(n))
	padding := bar.Content - end
	if row := bar.View - padding; padding > 0 && row > 0 {
		lines += padding / row
		last += max(0, bar.Offset+bar.View-end) / row
	}
	return mmLayout(lines, bar.Box.H, bar.Offset, bar.View, bar.Content, first, last)
}
