package app

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Windows 字符格由画布绘制，直接检查与绘制相同的终端快照。
func terminalContains(a *App, text string) bool {
	tp := a.ide.tpc()
	if tp.scr == nil {
		return false
	}
	return strings.Contains(tp.rowsText(0, tp.scr.LineCount()), text)
}

func shellReady(a *App) bool {
	if runtime.GOOS == "windows" {
		return terminalContains(a, ">")
	}
	return terminalContains(a, "$") || terminalContains(a, "#")
}

func typeShell(tt *ui.Tester, sh, powershell string) {
	if runtime.GOOS == "windows" {
		tt.Type(powershell)
	} else {
		tt.Type(sh)
	}
}

// 真实终端面板:IDE 里打开底部终端后起 shell,键盘输入能到达 shell,输出画回界面。
func TestRealTerminalPanel(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	a, tt := newTestApp(t)
	a.SetProject(t.TempDir())
	a.ide.bottomOpen, a.ide.bottomTab = true, "term"
	t.Cleanup(a.CloseTerminals)

	pump := func(until func() bool, what string) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if until() {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatalf("等不到:%s;当前文字 %v", what, tt.Texts())
	}
	pump(func() bool { return a.ide.tpc().t != nil }, "终端启动")
	pump(func() bool { return shellReady(a) }, "出现提示符")
	settleTermLayout(tt)

	typeShell(tt, "printf 'ab%s' cd", "'ab'+'cd'")
	tt.Key(0, ui.KeyEnter)
	pump(func() bool { return terminalContains(a, "abcd") }, "命令输出 abcd")

	// Windows 打字由输入法提交，其他平台还支持在只有按键事件时补发字符。
	if runtime.GOOS == "windows" {
		tt.Type("echo XY")
	} else {
		tt.Key(0, ui.KeyE)
		tt.Key(0, ui.KeyC)
		tt.Key(0, ui.KeyH)
		tt.Key(0, ui.KeyO)
		tt.Key(0, ui.KeySpace)
		tt.Key(ui.Shift, ui.KeyX)
		tt.Key(ui.Shift, ui.KeyY)
	}
	tt.Key(0, ui.KeyEnter)
	pump(func() bool { return terminalContains(a, "\nXY") }, "补发的按键输出 XY")

	// Ctrl-D 让 shell 退出,界面提示可重新开始
	if runtime.GOOS == "windows" {
		tt.Type("exit")
		tt.Key(0, ui.KeyEnter)
	} else {
		tt.Key(ui.Ctrl, ui.KeyD)
	}
	pump(func() bool {
		return tt.HasText("按回车重新开始") || containsText(tt.Texts(), "按回车重新开始")
	}, "退出提示")
	tt.Key(0, ui.KeyEnter)
	pump(func() bool { return a.ide.tpc().t != nil && !exitedNow(a) }, "回车后重新启动")
}

// settleTermLayout 等形态切换 / 开合的布局动画放完再往终端里打字:
// 面板尺寸变化会给 shell 发 SIGWINCH,shell 收到后重画提示符,会把刚输出、还没换行的内容擦掉。
func settleTermLayout(tt *ui.Tester) {
	tt.Advance(time.Second)
	time.Sleep(300 * time.Millisecond)
	tt.Frame()
}

func exitedNow(a *App) bool { ex, _ := a.ide.tpc().t.Exited(); return ex }

func containsText(ts []string, sub string) bool {
	for _, s := range ts {
		if len(s) >= len(sub) {
			for i := 0; i+len(sub) <= len(s); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
		}
	}
	return false
}

// 字母键在 Key 枚举里是连续的(termKey 用差值换算字母)。
func TestKeyLettersContiguous(t *testing.T) {
	if ui.KeyZ-ui.KeyA != 25 || ui.Key9-ui.Key0 != 9 {
		t.Fatal("Key 枚举里字母 / 数字不连续,termKey 的换算要改")
	}
	if c, _, ok := termKey(ui.KeyC, ui.Ctrl); !ok || c != 'c' {
		t.Fatalf("Ctrl-C 编码 %q %v", c, ok)
	}
	if _, _, ok := termKey(ui.KeyC, 0); ok {
		t.Fatal("普通字母应等 InputText")
	}
}

// 真实终端里:拖选输出 → ⌘C 复制;⌘F 打开查找并命中;⌘+ 放大字号。
func TestRealTerminalSelectFind(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	a, tt := newTestApp(t)
	a.SetProject(t.TempDir())
	a.ide.bottomOpen, a.ide.bottomTab = true, "term"
	t.Cleanup(a.CloseTerminals)
	pump := func(until func() bool, what string) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if until() {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatalf("等不到:%s;当前文字 %v", what, tt.Texts())
	}
	pump(func() bool { return shellReady(a) }, "提示符")
	typeShell(tt, "printf 'zq%s\\n' xwvu", "'zq'+'xwvu'")
	tt.Key(0, ui.KeyEnter)
	pump(func() bool { return terminalContains(a, "zqxwvu") }, "输出 zqxwvu")

	// 在真实屏幕里找到输出行,双击选词(指针坐标换算由 TestTermSelectionCopyAndWord 与手工验证覆盖)
	tp := a.ide.tpc()
	row := -1
	for i, ln := range tp.scr.Lines {
		if strings.TrimRight(strings.Join(lineCells(ln), ""), " ") == "zqxwvu" {
			row = i
		}
	}
	if row < 0 {
		t.Fatalf("屏幕里没有输出行 zqxwvu")
	}
	tp.wordAt(cellPos{row, 2})
	if got := tp.selectedText(); got != "zqxwvu" {
		t.Fatalf("双击选词得到 %q", got)
	}

	// ⌘F:焦点在终端时打开查找,输入后命中 ≥1
	a.termFocus = tp
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !a.ide.tpc().find.open {
		t.Fatal("⌘F 应打开终端查找")
	}
	// 选中了文字时,它就是初始查询
	if a.ide.tpc().find.query != "zqxwvu" {
		t.Fatalf("初始查询应是选中的文字,实际 %q", a.ide.tpc().find.query)
	}
	pump(func() bool { return len(a.ide.tpc().find.hits) >= 1 }, "查找命中")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	// 退场动画放完后状态要真的收尾:曾经搜索条画没了,open 仍为 true,命中高亮一直残留
	pump(func() bool { return !a.ide.tpc().find.open }, "Esc 关闭查找(含退场动画收尾)")
	if d := a.rowDeco(a.ide.tpc(), row, 80); len(d.hits) != 0 {
		t.Fatalf("关闭查找后不该还有命中高亮:%v", d.hits)
	}

	before := a.prefs.Int(pTermFont, termFontDefault)
	a.termFocus = tp
	tt.Key(ui.Cmd, ui.KeyEqual)
	tt.Frame()
	if a.prefs.Int(pTermFont, 12) != before+1 {
		t.Fatalf("⌘+ 应把字号 %d 加到 %d,实际 %d", before, before+1, a.prefs.Int(pTermFont, 12))
	}
}

// 终端选择与复制:真 shell 输出 → 鼠标拖选 → 「拷贝」命令(菜单 / ⌘C)把选中文字写进剪贴板。
func TestTerminalSelectAndCopy(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	a, tt := newTestApp(t)
	a.SetProject(t.TempDir())
	a.ide.bottomOpen, a.ide.bottomTab = true, "term"
	t.Cleanup(a.CloseTerminals)
	pump := func(until func() bool, what string) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(30 * time.Millisecond) {
			tt.Frame()
			if until() {
				return
			}
		}
		if tp := a.ide.tpc(); tp != nil && tp.scr != nil {
			for i, ln := range tp.scr.Lines {
				var sb strings.Builder
				for _, r := range ln {
					sb.WriteString(r.Text)
				}
				t.Logf("屏幕 %d: %q", i, sb.String())
			}
		}
		t.Fatalf("等不到:%s;当前文字 %v", what, tt.Texts())
	}
	pump(func() bool { return a.ide.tpc().t != nil }, "终端启动")
	pump(func() bool { return shellReady(a) }, "提示符")
	settleTermLayout(tt)
	typeShell(tt, "printf 'copy-%s-me' target", "'copy-'+'target-me'")
	tt.Key(0, ui.KeyEnter)
	// 看屏幕快照而不是界面文字:输出与下一个提示符常在同一刷新里到达(同一行),界面文字里没有单独的 copy-target-me
	pump(func() bool {
		tp := a.ide.tpc()
		if tp == nil || tp.scr == nil {
			return false
		}
		for _, ln := range tp.scr.Lines {
			var sb strings.Builder
			for _, r := range ln {
				sb.WriteString(r.Text)
			}
			if strings.HasPrefix(sb.String(), "copy-target-me") {
				return true
			}
		}
		return false
	}, "输出 copy-target-me")

	// 在画面快照里找到输出行,直接设选区(鼠标拖选的换算另有单测)
	tp := a.ide.tpc()
	row := -1
	for i, ln := range tp.scr.Lines {
		var sb strings.Builder
		for _, r := range ln {
			sb.WriteString(r.Text)
		}
		if strings.HasPrefix(sb.String(), "copy-target-me") {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("画面里没有输出行 copy-target-me")
	}
	tp.sel = termSel{on: true, a: cellPos{row, 0}, b: cellPos{row, len("copy-target-me") - 1}}
	if got := tp.selectedText(); got != "copy-target-me" {
		t.Fatalf("选中的文字 %q", got)
	}

	tt.Command("copy")
	tt.Frame()
	if got := tt.Clipboard(); got != "copy-target-me" {
		t.Fatalf("「拷贝」命令后剪贴板 %q", got)
	}

	// ⌘C 按键本身(没有经过系统菜单时)也应复制,而不是被吞掉
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()
	if got := tt.Clipboard(); got != "copy-target-me" {
		t.Fatalf("⌘C 按键后剪贴板 %q", got)
	}
}

// OSC 133:命令块在命令行上出成败点,点击复制这条命令的输出。
// 直接让 shell 打印 OSC 序列(B = 命令开始,C;2 = 以退出码 2 结束),不依赖用户的 shell 配置。
func TestTermCommandBlockDecoration(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	a, tt := newTestApp(t)
	a.SetProject(t.TempDir())
	a.ide.bottomOpen, a.ide.bottomTab = true, "term"
	t.Cleanup(a.CloseTerminals)
	pump := func(until func() bool, what string) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if until() {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatalf("等不到:%s;当前文字 %v", what, tt.Texts())
	}
	pump(func() bool { return shellReady(a) }, "提示符")
	// ConPTY 会合并同一帧的光标移动，分开写命令边界和输出，让真实终端提交画面。
	typeShell(tt, `printf '\033]133;B\007blk-out-1\nblk-out-2\n\033]133;C;2\007'`, "([char]27+']133;B'+[char]7),('blk-out-1'+[Environment]::NewLine+'blk-out-2'+[Environment]::NewLine),([char]27+']133;C;2'+[char]7) | ForEach-Object { [Console]::Write($_); Start-Sleep -Milliseconds 120 }")
	tt.Key(0, ui.KeyEnter)
	pump(func() bool { return terminalContains(a, "\nblk-out-2") }, "输出")
	tp := a.ide.tpc()
	pump(func() bool {
		for _, b := range tp.t.CommandBlocks() {
			if b.Done {
				return true
			}
		}
		return false
	}, "命令块收尾")
	bl := tp.t.CommandBlocks()
	if len(bl) != 1 || bl[0].ExitOK || bl[0].Exit != 2 {
		t.Fatalf("命令块应为一个失败(退出码 2)的块:%+v", bl)
	}
	tt.Frame()
	cmdRow := bl[0].StartRow - tp.scr.LineBase - 1
	d := a.rowDeco(tp, cmdRow, tp.scr.Cols)
	if d.cmd != -1 || d.cmdExit != 2 || d.cmdCopy == nil {
		t.Fatalf("命令行应有失败装饰:%+v", d)
	}
	// 输出行本身不该再有圆点
	if d2 := a.rowDeco(tp, cmdRow+1, tp.scr.Cols); d2.cmd != 0 {
		t.Fatalf("输出行不该有装饰:%+v", d2)
	}
	d.cmdCopy()
	if a.copyText != "blk-out-1\nblk-out-2" {
		t.Fatalf("复制到的输出 %q，命令块 %+v，起始行 %d，屏幕 %q", a.copyText, bl, tp.scr.LineBase, tp.rowsText(0, tp.scr.LineCount()))
	}
}

// 叠在终端正文上的控件(提示条按钮、搜索条、「↓ 回到底部」)要能点:
// 正文的选择处理不能把按下事件吃掉。以前点它们只会在终端里画出一块选区,按钮从不触发。
func TestTermOverlayPassesPointer(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	a, tt := newTestApp(t)
	a.SetProject(t.TempDir())
	a.ide.bottomOpen, a.ide.bottomTab = true, "term"
	t.Cleanup(a.CloseTerminals)
	deadline := time.Now().Add(10 * time.Second)
	tp := a.ide.tpc()
	for time.Now().Before(deadline) && tp.t == nil {
		tt.Frame()
		time.Sleep(30 * time.Millisecond)
	}
	if tp.t == nil {
		t.Fatal("终端没起来")
	}
	tp.over = []ui.Rect{{X: 100, Y: 50, W: 80, H: 20}}
	down := func(x, y float32) bool {
		return a.termInput(nil, tp, ui.InputEvent{Kind: ui.InputPointerDown, X: x, Y: y})
	}
	if down(120, 60) {
		t.Fatal("按在覆盖控件上应放行(返回 false),交给控件自己")
	}
	if tp.sel.drag {
		t.Fatalf("按在覆盖控件上不该开始选择:%+v", tp.sel)
	}
	if !down(300, 60) {
		t.Fatal("按在正文上应由终端处理(开始选择)")
	}
	if !tp.sel.drag {
		t.Fatal("按在正文上应开始选择")
	}
}

func newTermHistoryTester(t *testing.T) (*App, *termPanel, *ui.Tester) {
	t.Helper()
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.screen = ScreenWork
	a.ide.bottomOpen, a.ide.bottomTab = true, "term"
	a.prefs.Set(pTermCopyOnSelect, true)
	a.prefs.Set(pTermWheel, 3)
	tp := a.ide.tpc()
	tp.preview = "grid"
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.Box(c).Height(32).Shrink(0)
			a.termPreviewGrid(c, tp)
		})
	}, 640, 240)
	tester.Frame()
	tester.Frame()
	if tp.viewH <= 0 || tp.st.MaxY <= tp.viewH {
		t.Fatalf("预览应有可跨页的历史：视口 %v，偏移上限 %v", tp.viewH, tp.st.MaxY)
	}
	return a, tp, tester
}

func TestTermSelectionAcrossPages(t *testing.T) {
	for _, direction := range []string{"向上", "向下"} {
		t.Run(direction, func(t *testing.T) {
			_, tp, tester := newTermHistoryTester(t)
			x := tp.bodyR.X + padXTerm + tp.cellW/2
			top := tp.bodyR.Y + tp.viewTop
			edgeY := top - 4
			if direction == "向下" {
				tp.st.Y = 0
				tester.Frame()
				edgeY = top + tp.viewH + 4
			}
			start := tp.scrollY()
			tester.Press(x, top+tp.viewH/2)
			anchor := tp.sel.a
			tester.Move(x, edgeY)
			for range 16 {
				tester.Advance(termDragInterval)
			}
			finish := tp.scrollY()
			if direction == "向上" && start-finish < tp.viewH || direction == "向下" && finish-start < tp.viewH {
				t.Fatalf("指针停在%s边缘时应持续滚过一屏：%v → %v", direction, start, finish)
			}
			if tp.sel.a != anchor || !tp.sel.on {
				t.Fatalf("选区起点不应跟着视口移动：%+v", tp.sel)
			}
			tester.Release(x, edgeY)
			tester.Advance(4 * termDragInterval)
			if tp.sel.drag || tp.selFresh || tp.scrollY() != finish {
				t.Fatalf("在正文外松手后仍在拖选或滚动：%+v %v", tp.sel, tp.scrollY())
			}
			if text := tester.Clipboard(); text != tp.selectedText() || float32(strings.Count(text, "\n"))*termLineH < tp.viewH {
				t.Fatalf("剪贴板应包含全部跨页选区：%q", text)
			}
		})
	}
}

func TestTermRightClickCopiesSelection(t *testing.T) {
	for _, setting := range []int{0, 1} {
		a, tp, tester := newTermHistoryTester(t)
		a.prefs.Set(pTermCopyOnSelect, false)
		a.prefs.Set(pTermRightClick, setting)
		tp.sel = termSel{on: true, a: cellPos{0, 0}, b: cellPos{1, 4}}
		want := tp.selectedText()
		if want == "" {
			t.Fatal("预览应有可复制的文字")
		}
		tester.SetClipboard("原剪贴板")
		x := tp.bodyR.X + padXTerm + tp.cellW/2
		y := tp.bodyR.Y + tp.viewTop + tp.viewH/2
		tester.PressButton(1, x, y)
		tester.ReleaseButton(1, x, y)
		if tester.Clipboard() != want || tp.sel.on || a.termPasteReq != nil {
			t.Fatalf("右键设置 %d：应复制完整选区、取消高亮而不粘贴，得到 %q", setting, tester.Clipboard())
		}
	}
}

func TestTermSelectionWheelAndCancel(t *testing.T) {
	_, tp, tester := newTermHistoryTester(t)
	old := termSel{on: true, a: cellPos{0, 0}, b: cellPos{0, 1}}
	tp.sel = old
	tester.SetClipboard("原剪贴板")
	x := tp.bodyR.X + padXTerm + tp.cellW/2
	y := tp.bodyR.Y + tp.viewTop + tp.viewH/2
	tester.Press(x, y)
	anchor := tp.sel.a
	start := tp.scrollY()
	tester.Scroll(x, y, 0, -100)
	if tp.scrollY() >= start || !tp.sel.on || tp.sel.a != anchor || tp.sel.b.row >= anchor.row {
		t.Fatalf("拖选中向上滚轮应立即扩展选区：%+v", tp.sel)
	}
	tester.Move(x, tp.bodyR.Y+tp.viewTop-4)
	tester.CancelPress()
	finish := tp.scrollY()
	tester.Advance(4 * termDragInterval)
	if tp.sel != old || tp.selFresh || tp.scrollY() != finish || tester.Clipboard() != "原剪贴板" {
		t.Fatalf("取消应恢复选区、停止滚动且不复制：%+v %v %q", tp.sel, tp.scrollY(), tester.Clipboard())
	}
}
