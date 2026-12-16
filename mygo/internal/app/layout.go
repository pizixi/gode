package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

// 栏宽 / 面板高度的拖拽调整(对标 VS Code 的 Sash:悬停出现强调色细线、拖动实时生效、双击恢复默认、
// 首选尺寸随项目会话保存,窗口变小时只限制显示尺寸)。
//
//	side   导航栏宽度            180 – 420   默认 228(方案 C 212)
//	panel  底部面板高度           96 – 工作区高度 − 120   默认 172(问题 / 引用 236)
const (
	lySide         = "side"
	lyPanel        = "panel"
	lyRightPanel   = "rightPanel"
	lyTermList     = "termList"
	lySideOutline  = "sideOutline"
	lySideTimeline = "sideTimeline"
	lyScmGraph     = "scmGraph" // 源代码管理底部「图形」分区高度
)

const (
	sideOutlineDef  float32 = 140
	sideTimelineDef float32 = 160
	sideSecMin      float32 = 64
	sideSecMax      float32 = 280
)

// layoutSizes 是用户拖出来的尺寸(0 = 用默认值)。
type layoutSizes struct {
	side, panel, rightPanel float32
	termList                float32   // 竖向终端列表宽(term.listWidth)
	sideOutline             float32   // 左栏「大纲」展开高度
	sideTimeline            float32   // 左栏「时间线」展开高度
	scmGraph                float32   // 源代码管理「图形」分区高度(0 = 默认)
	resizing                string    // 正在拖的把手(拖动期间面板的宽度过渡关闭,否则会跟不上鼠标)
	lastDrag                time.Time // 最近一次拖动(松手后几帧内仍不开过渡)
	panelMax                bool      // 底部面板最大化(占满工作区)
	lastW                   float32   // 上一帧窗口宽度
	winResizeAt, structAt   time.Time // 窗口宽度最近一次变化 / 栏开合结构最近一次变化
	sig                     layoutSig
}

type projectLayout struct {
	Nav          string        `json:"nav,omitempty"`
	BottomTab    string        `json:"bottomTab,omitempty"`
	RightView    rightViewKind `json:"rightView,omitempty"`
	SideHidden   bool          `json:"sideHidden,omitempty"`
	BottomOpen   bool          `json:"bottomOpen,omitempty"`
	RightOpen    bool          `json:"rightOpen,omitempty"`
	PanelMax     bool          `json:"panelMax,omitempty"`
	Side         float32       `json:"side,omitempty"`
	Panel        float32       `json:"panel,omitempty"`
	RightPanel   float32       `json:"rightPanel,omitempty"`
	TermList     float32       `json:"termList,omitempty"`
	SideOutline  float32       `json:"sideOutline,omitempty"`
	SideTimeline float32       `json:"sideTimeline,omitempty"`
	ScmGraph     float32       `json:"scmGraph,omitempty"`
}

func (a *App) captureProjectLayout() projectLayout {
	if a.zenLayout != nil {
		return *a.zenLayout
	}
	return projectLayout{
		Nav: a.nav, BottomTab: a.ide.bottomTab, RightView: a.ide.rightView,
		SideHidden: !a.sideOpen && !a.fit.side, BottomOpen: a.ide.bottomOpen, RightOpen: a.ide.rightOpen,
		PanelMax: a.ly.panelMax, Side: a.ly.side, Panel: a.ly.panel, RightPanel: a.ly.rightPanel,
		TermList: a.ly.termList, SideOutline: a.ly.sideOutline, SideTimeline: a.ly.sideTimeline, ScmGraph: a.ly.scmGraph,
	}
}

func (a *App) toggleZen() {
	d := a.ide
	a.screen = ScreenWork
	if saved := a.zenLayout; saved != nil {
		a.zenLayout = nil
		a.nav, d.bottomTab, d.rightView = saved.Nav, saved.BottomTab, saved.RightView
		a.sideOpen, d.bottomOpen, d.rightOpen, a.ly.panelMax = !saved.SideHidden, saved.BottomOpen, saved.RightOpen, saved.PanelMax
		a.fit = autoFit{}
		a.fitPanels()
	} else {
		layout := a.captureProjectLayout()
		a.zenLayout = &layout
		a.sideOpen, d.bottomOpen, d.rightOpen, a.ly.panelMax = false, false, false, false
		a.fit.side = false
	}
	a.focusEditor = d.cur()
	log.Info("切换专注模式", "enabled", a.zenLayout != nil)
}

func (a *App) applyProjectLayout(layout projectLayout) {
	a.nav = "files"
	if layout.Nav == "search" || layout.Nav == "scm" {
		a.nav = layout.Nav
	}
	a.ide.bottomTab = "term"
	if layout.BottomTab == "problems" || layout.BottomTab == "output" {
		a.ide.bottomTab = layout.BottomTab
	}
	a.ide.rightView = ""
	if layout.RightView == rightViewTerminal || layout.RightView == rightViewFiles {
		a.ide.rightView = layout.RightView
	}
	a.sideOpen, a.ide.bottomOpen, a.ide.rightOpen = !layout.SideHidden, layout.BottomOpen, layout.RightOpen
	a.fit = autoFit{}
	a.ly = layoutSizes{
		side: layout.Side, panel: layout.Panel, rightPanel: layout.RightPanel,
		termList:    clampF(orDef(layout.TermList, termListDefW), termListMinW, termListMaxW),
		sideOutline: layout.SideOutline, sideTimeline: layout.SideTimeline, scmGraph: layout.ScmGraph,
		panelMax: layout.PanelMax,
	}
}

func orDef(v, def float32) float32 {
	if v <= 0 {
		return def
	}
	return v
}

// sideW 取当前导航栏宽度。
func (a *App) sideW() float32 {
	return clampF(orDef(a.ly.side, a.sideWidth()), 180, 420)
}

func (a *App) panelHeight() float32 {
	def := float32(172)
	if a.ide.bottomTab == "problems" || a.ide.bottomTab == "refs" {
		def = 236
	}
	hi := max(120, a.winH-theme.HBar-theme.HTab-120)
	return clampF(orDef(a.ly.panel, def), 96, hi)
}

func clampF(v, lo, hi float32) float32 { return min(max(v, lo), hi) }

// noMotion 是「立即生效」的过渡:时长取负数 = 每次变化直接显示。
// 注意不能写成零值 ElementTransition{}:框架里「什么都没选 = 全部属性都做 200 ms 缓动」,
// 拖动分隔线时面板会落后于指针、与相邻区域错位(曾让编辑器文字透到底部面板标签条上)。
var noMotion = ui.ElementTransition{Duration: -1}

// instantLayout 此刻面板尺寸应直接跟随(不做过渡)。
func (a *App) instantLayout() bool {
	if a.ly.resizing != "" || kit.Since(a.ly.lastDrag) < 200*time.Millisecond {
		return true
	}
	// 窗口宽度正在连续变化,且没有哪一栏刚被收起 / 展开:连续缩放 = 立即跟随
	return kit.Since(a.ly.winResizeAt) < 250*time.Millisecond && kit.Since(a.ly.structAt) > 500*time.Millisecond
}

// trackLayout 每帧调用:记录窗口宽度是否在变,以及栏的开合结构是否变了(变了才值得做收起 / 展开动画)。
func (a *App) trackLayout() {
	if a.ly.resizing == lyRightPanel && !a.rightPanelShown() {
		a.ly.resizing = ""
	}
	if a.winW != a.ly.lastW {
		if a.ly.lastW != 0 {
			a.ly.winResizeAt = kit.Now()
		}
		a.ly.lastW = a.winW
	}
	sig := layoutSig{a.sideOpen, a.useSideDrawer(), a.ide.bottomOpen, a.ly.panelMax}
	if sig != a.ly.sig {
		if a.ly.sig != (layoutSig{}) {
			a.ly.structAt = kit.Now()
		}
		a.ly.sig = sig
	}
}

type layoutSig struct {
	side, drawer, panel, panelMax bool
}

// resizeHandle 在面板的一条边内侧放一条拖拽把手。edge:
//
//	"l" 把手在面板左缘,向左拖变宽   "r" 在右缘,向右拖变宽   "t" 在上缘,向上拖变高
//
// cur 是当前尺寸,set 写回新尺寸,lo / hi 是范围,def 是双击恢复的默认值。
func (a *App) resizeHandle(c *ui.Context, key, edge string, cur, def, lo, hi float32, set func(float32)) {
	t := a.tk
	vertical := edge == "t"
	h := ui.Box(c).Key("rz-" + key).Absolute()
	if vertical {
		h.Left(0).Right(0).Top(-3).Height(7).Cursor(ui.CursorResizeNS)
	} else {
		h.Top(0).Bottom(0).Width(7).Cursor(ui.CursorResizeEW)
		if edge == "l" {
			h.Left(-3)
		} else {
			h.Right(-3)
		}
	}
	dx, dy, dragging := h.Dragged()
	if dragging {
		var d float32
		switch edge {
		case "l":
			d = -dx
		case "r":
			d = dx
		default:
			d = -dy
		}
		if d != 0 {
			set(clampF(cur+d, lo, hi))
		}
		a.ly.resizing, a.ly.lastDrag = key, kit.Now()
	} else if a.ly.resizing == key {
		a.ly.resizing = ""
	}
	if h.DoubleClicked() {
		set(def)
	}
	lit := dragging || h.Hovered()
	h.Children(func() {
		line := ui.Box(c).Background(t.Ac).Opacity(h.AnimateTo("lit", map[bool]float32{true: .85, false: 0}[lit], uiFade))
		if vertical {
			line.Absolute().Left(0).Right(0).Top(3).Height(2)
		} else {
			// 竖线上下各缩进一个面板圆角半径:相邻面板是圆角岛时,线不再从圆角处凸出去
			in := a.handleCornerInset(key)
			line.Absolute().Top(in).Bottom(in).Left(2.5).Width(2)
		}
	})
}

// handleCornerInset 返回竖向拖拽把手的强调线上下需要缩进的距离。
// 参数 key 是把手标识(lySide 紧挨圆角面板,其余在面板内部不需要缩进)。
// 返回值:方案 B(圆角岛)下等于面板圆角半径,其余方案为 0。
func (a *App) handleCornerInset(key string) float32 {
	if a.tk.Scheme.ID != "b" {
		return 0
	}
	switch key {
	case lySide, lyRightPanel:
		return a.tk.RLg()
	}
	return 0
}

var uiFade = ui.Animation{Duration: kit.DurFast, Ease: kit.EaseOut}
