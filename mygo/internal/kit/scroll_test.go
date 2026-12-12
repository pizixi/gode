package kit

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/theme"
)

func TestHorizontalWheelOnHScroll(t *testing.T) {
	Use(theme.Resolve(theme.Palettes[0], theme.Schemes[0], ""))
	SetScrollbarMode(ScrollbarFollowSystem)
	var st ui.ScrollState
	tt := ui.NewTester(func(c *ui.Context) {
		HScroll(c).Key("strip").TrackScroll(&st).Width(200).Height(40).Children(func() {
			ui.Box(c).Width(800).Height(30).Shrink(0)
		})
	}, 200, 40)
	tt.Move(100, 20)
	// 纯横向容器只认 dx;鼠标纵向刻度需 Shift 转换,见 MyGo ui/input.go(测试里 Wheel 不带 Mods,故用 dx 测)。
	tt.Wheel(100, 20, 40, 0)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if st.X <= 0 {
		t.Fatalf("横向容器滚轮未横向滚动: X=%v", st.X)
	}
}

func TestShiftWheelViaScrollBoth(t *testing.T) {
	Use(theme.Resolve(theme.Palettes[0], theme.Schemes[0], ""))
	SetScrollbarMode(ScrollbarFollowSystem)
	var st ui.ScrollState
	tt := ui.NewTester(func(c *ui.Context) {
		XYScroll(c).Key("both").TrackScroll(&st).Width(200).Height(120).Children(func() {
			ui.Box(c).Width(600).Height(400).Shrink(0)
		})
	}, 200, 120)
	tt.Move(100, 60)
	// Shift+滚轮:框架把 dy 转为 dx;用 Scroll(精确)模拟 Shift 后的横向增量。
	tt.Scroll(100, 60, 40, 0)
	tt.Frame()
	if st.Y != 0 {
		t.Fatalf("精确横向滚动不应改 Y: Y=%v", st.Y)
	}
	if st.X <= 0 {
		t.Fatalf("双向容器应横向滚动: X=%v", st.X)
	}
}

func TestScrollBarHidesAfterIdle(t *testing.T) {
	base := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	var slot scrollSlot
	st := &ui.ScrollState{}
	if shown, delay := slot.visibility(base, st, false); shown || delay != 0 {
		t.Fatal("刚出现、没有滚动过,不应显示滚动条")
	}
	st.Y = 40 // 偏移变化 = 有滚动(键盘 / 拖动 / 程序也算)
	if shown, delay := slot.visibility(base, st, false); !shown || delay != 3*time.Second {
		t.Fatal("滚动后应显示滚动条并安排三秒后刷新")
	}
	if shown, delay := slot.visibility(base.Add(2900*time.Millisecond), st, false); !shown || delay != 100*time.Millisecond {
		t.Fatal("静止 2.9 秒后只需等待剩余时间")
	}
	if shown, delay := slot.visibility(base.Add(3*time.Second), st, false); shown || delay != 0 {
		t.Fatal("静止满 3 秒应隐藏")
	}
	if shown, delay := slot.visibility(base.Add(30*time.Second), st, true); !shown || delay != 0 {
		t.Fatal("停在轨道上应一直显示且无需计时")
	}
	if shown, delay := slot.visibility(base.Add(time.Minute), st, false); !shown || delay != scrollIdle {
		t.Fatal("离开轨道后应重新计时")
	}
}

func TestScrollBarModeAppliesFlags(t *testing.T) {
	Use(theme.Resolve(theme.Palettes[0], theme.Schemes[0], ""))
	defer SetScrollbarMode(ScrollbarAutoHide)
	var st ui.ScrollState
	var slot *scrollSlot
	builds := 0
	build := func(c *ui.Context) {
		builds++
		view := VScroll(c).Key("flag-test").TrackScroll(&st).Width(200).Height(100).buildScroll()
		slot = scrollSlotFor(view)
		view.Children(func() {
			ui.Box(c).Width(100).Height(600).Shrink(0)
		})
	}
	SetScrollbarMode(ScrollbarAutoHide)
	tt := ui.NewTester(build, 200, 100)
	tt.Frame()
	tt.Scroll(100, 50, 0, 40)
	tt.Frame()
	if !slot.hideAt.After(tt.Now()) {
		t.Fatal("滚动后应进入显示期")
	}
	tt.Move(198, 50) // 右边缘 = 滚动条轨道
	if !slot.edge {
		t.Fatal("指针移到右边缘应记为在滚动条上")
	}
	tt.Move(50, 50)
	if slot.edge {
		t.Fatal("指针离开边缘应清除")
	}
	tt.Advance(time.Second)
	before := builds
	tt.Advance(time.Second)
	if builds != before {
		t.Fatal("等待滚动条隐藏期间不应持续重建")
	}
	tt.Advance(time.Second)
	if builds == before || slot.hideAt.After(tt.Now()) {
		t.Fatal("到期后应唤醒并隐藏滚动条")
	}
}
