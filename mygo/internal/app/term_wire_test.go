package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTermStartUsesBoundedScrollback(test *testing.T) {
	app := New(Options{Demo: true})
	for _, sample := range []struct {
		stored any
		want   int
	}{
		{nil, 10000}, {" 2048 ", 2048}, {float64(4096), 4096}, {"1", 500}, {0, 500},
		{"900000", 50000}, {60000, 50000}, {"999999999999999999999", 50000},
		{"无效", 10000}, {"", 10000}, {512.5, 10000},
	} {
		app.prefs.Update(map[string]any{pTermScrollback: sample.stored})
		if got := app.TermStartOpts(80, 24, "").Scrollback; got != sample.want {
			test.Errorf("回看偏好 %v：启动容量为 %d，期望 %d", sample.stored, got, sample.want)
		}
	}
}

func TestScrollbackEditLeavesLastAppliedValueInUse(test *testing.T) {
	app := New(Options{Demo: true})
	app.setScrollback(2000)
	for _, input := range []string{"", "20.5", "499", "50001"} {
		app.set.scrollbackText, app.set.scrollbackDirty = input, true
		app.applyScrollbackInput()
		if !app.set.scrollbackDirty || app.termScrollback() != 2000 {
			test.Fatalf("无效输入 %q 不应改变已应用值", input)
		}
	}
	app.set.scrollbackText = " 50000 "
	app.applyScrollbackInput()
	if app.set.scrollbackDirty || app.prefs.Str(pTermScrollback, "") != "50000" {
		test.Fatal("应用后应写入兼容旧版的数字字符串")
	}
	app.resetPref(setRow{key: pTermScrollback})
	if app.prefs.Has(pTermScrollback) || app.termScrollback() != defaultScrollback {
		test.Fatal("恢复默认应清除覆盖值")
	}
}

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
