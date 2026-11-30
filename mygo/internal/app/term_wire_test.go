package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTermScrollDirectionAndBounds(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.prefs.Set(pTermWheel, 2)
	tp := &termPanel{st: ui.ScrollState{Y: math.MaxFloat32, MaxY: 1000}}
	step := 2 * termLineH
	tp.scrollBy(a.termScrollDelta(ui.InputEvent{DY: -120}))
	if want := tp.st.MaxY - step; tp.st.Y != want {
		t.Fatalf("从底部向上应只移动两行: %v，预期 %v", tp.st.Y, want)
	}
	tp.scrollBy(a.termScrollDelta(ui.InputEvent{DY: 120}))
	if tp.st.Y != tp.st.MaxY || tp.scrollBy(step) {
		t.Fatalf("向下应回到底部且不跳动: %v", tp.st.Y)
	}
	top := float32(.5)
	tp.st.Y = top
	tp.scrollBy(-step)
	if tp.st.Y != 0 || tp.scrollBy(-step) {
		t.Fatalf("向上不应越过顶部: %v", tp.st.Y)
	}
	if delta := a.termScrollDelta(ui.InputEvent{DY: -.5, Precise: true}); delta != -.5 {
		t.Fatalf("精确滚动应保留方向和位移: %v", delta)
	}
}

func TestParseFontFamiliesAndEnv(t *testing.T) {
	if got := parseTermEnv("FOO=bar\n#cmt\nBAD\nBAR=baz"); len(got) != 2 || got[0] != "FOO=bar" {
		t.Fatalf("env parse: %v", got)
	}
	if args := parseShellArgs("-l -i"); len(args) != 2 {
		t.Fatalf("args: %v", args)
	}
}

func TestTermCloseConfirmPref(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.prefs.Set(pTermCloseConfirm, 2)
	if a.termCloseNeedsConfirm(true) {
		t.Fatal("永不确认")
	}
	a.prefs.Set(pTermCloseConfirm, 1)
	if !a.termCloseNeedsConfirm(false) {
		t.Fatal("始终确认")
	}
}
