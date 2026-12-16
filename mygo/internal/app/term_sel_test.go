package app

import (
	"math"
	"slices"
	"strings"
	"testing"

	"gode/internal/term"
)

func TestWordBound(t *testing.T) {
	const text = "foo bar"
	if !wordBound(text, 0, 3) || !wordBound(text, 4, 7) {
		t.Fatal("应对齐整词")
	}
	if wordBound(text, 1, 3) {
		t.Fatal("中间子串不算全词")
	}
}

func TestStickyTerminalCommand(t *testing.T) {
	tm := term.NewPreview(72, 7, termCommandDemoOutput())
	tp := &termPanel{reflowDemo: tm, scr: tm.ViewSnapshot()}
	tp.st.Y, tp.st.MaxY = 25*termLineH, 50*termLineH
	block, _, text := tp.stickyCommand()
	if text != "$ go test ./..." || !block.Done || block.Exit != 1 {
		t.Fatal(text, block)
	}
	tp.st.Y = tp.st.MaxY
	if _, _, text := tp.stickyCommand(); text != "" {
		t.Fatal("底部不应遮住输入", text)
	}
}

func fakeScreen(lines ...string) *term.Screen {
	s := &term.Screen{Cols: 80, Rows: len(lines)}
	for _, l := range lines {
		s.Lines = append(s.Lines, term.Line{{Text: l}})
	}
	return s
}

func TestTermCopyKeepsOnlyExplicitLineBreaks(t *testing.T) {
	const want = "12345中👩‍💻  续行\n结束"
	terminal := term.NewPreview(6, 2, "12345中👩‍💻  续行\r\n结束")
	for _, cols := range []int{6, 4, 26} {
		terminal.Resize(cols, 2)
		panel := &termPanel{scr: terminal.Snapshot(term.AllHistory)}
		panel.selectAll()
		if got := panel.selectedText(); got != want {
			t.Fatalf("%d 列复制输出不应插入软换行或丢失字素：%q", cols, got)
		}
	}
}

func TestTerminalReflowRestoresHistoryAnchorOrFollowsTail(t *testing.T) {
	terminal := term.NewPreview(40, 3, strings.Repeat("历史 · 需要自动折行的输出\r\n", 14)+"提示符")
	before := terminal.Snapshot(term.AllHistory)
	panel := &termPanel{scr: before}
	const row = 3
	panel.st.MaxY = 10 * termLineH
	panel.st.Y = padYTerm + (row+.5)*termLineH
	terminal.Resize(12, 3)
	after := terminal.Snapshot(term.AllHistory)
	mapped, ok := after.RowFrom(before, row)
	panel.useTermScreen(after)
	if want := padYTerm + (float32(mapped)+.5)*termLineH; !ok || mapped <= row || math.Abs(float64(panel.st.Y-want)) > .01 {
		t.Fatalf("应保留正在阅读的行和相对偏移：映射 %d，偏移 %v，期望 %v", mapped, panel.st.Y, want)
	}
	panel.st.Y = panel.st.MaxY
	terminal.Resize(28, 5)
	panel.useTermScreen(terminal.Snapshot(term.AllHistory))
	if panel.st.Y != math.MaxFloat32 {
		t.Fatal("停在底部时重排应继续跟随最新输出")
	}
}

func TestTermSelectionCopyAndWord(t *testing.T) {
	tp := &termPanel{scr: fakeScreen("hello world", "second line  ", "第三行 text")}
	tp.sel = termSel{on: true, a: cellPos{0, 6}, b: cellPos{1, 5}}
	if got := tp.selectedText(); got != "world\nsecond" {
		t.Fatalf("跨行选区文字 %q", got)
	}
	// 反向拖选结果相同
	tp.sel = termSel{on: true, a: cellPos{1, 5}, b: cellPos{0, 6}}
	if got := tp.selectedText(); got != "world\nsecond" {
		t.Fatalf("反向选区 %q", got)
	}
	tp.wordAt(cellPos{0, 2})
	if got := tp.selectedText(); got != "hello" {
		t.Fatalf("双击选词 %q", got)
	}
	tp.selectLine(cellPos{1, 3})
	if got := tp.selectedText(); got != "second line" {
		t.Fatalf("三击选行(去尾部空白) %q", got)
	}
	// 宽字符:每个汉字占两列,选中不丢字
	tp.sel = termSel{on: true, a: cellPos{2, 0}, b: cellPos{2, 5}}
	if got := tp.selectedText(); got != "第三行" {
		t.Fatalf("宽字符选区 %q", got)
	}
	tp.selectAll()
	if got := tp.selectedText(); got != "hello world\nsecond line\n第三行 text" {
		t.Fatalf("全选 %q", got)
	}
	if c0, c1, ok := tp.sel.span(1, 80); !ok || c0 != 0 || c1 != 80 {
		t.Fatalf("中间行整行覆盖 %v %v %v", c0, c1, ok)
	}
}

func TestWordBoundFull(t *testing.T) {
	const text = "前缀 中文 foo后"
	if !wordBound(text, len("前缀 "), len("前缀 中文")) {
		t.Fatal("独立的中文词应是全词")
	}
	if wordBound(text, len("前缀 中文 "), len("前缀 中文 foo")) {
		t.Fatal("紧邻中文的 foo 不应算全词")
	}
}

func TestTermFind(t *testing.T) {
	tp := &termPanel{scr: fakeScreen("Error: foo", "ok", "error again, ERROR")}
	tp.find = termFind{open: true, query: "error"}
	tp.refreshFind()
	if len(tp.find.hits) != 3 {
		t.Fatalf("不区分大小写应命中 3 处:%v", tp.find.hits)
	}
	if h := tp.find.hits[0]; h.row != 0 || h.c0 != 0 || h.c1 != 5 {
		t.Fatalf("第一处 %+v", h)
	}
	tp.find.cs, tp.find.key = true, ""
	tp.refreshFind()
	if len(tp.find.hits) != 1 || tp.find.hits[0].row != 2 {
		t.Fatalf("区分大小写只命中小写 error:%v", tp.find.hits)
	}
	tp.find.query, tp.find.key = "", ""
	tp.refreshFind()
	if len(tp.find.hits) != 0 {
		t.Fatal("空查询没有命中")
	}
}

func TestTermFindUsesGraphemeColumns(t *testing.T) {
	tp := &termPanel{scr: fakeScreen("中é👩‍💻X文", "", "💻x")}
	tp.find = termFind{open: true, query: "中|́|💻|x|文", re: true}
	tp.refreshFind()
	want := []termHit{{0, 0, 2}, {0, 2, 3}, {0, 3, 5}, {0, 5, 6}, {0, 6, 8}, {2, 0, 2}, {2, 2, 3}}
	if !slices.Equal(tp.find.hits, want) {
		t.Fatalf("正则命中位置 %v，预期 %v", tp.find.hits, want)
	}
	tp.find.query = "$"
	tp.refreshFind()
	if want := []termHit{{0, 8, 8}, {1, 0, 0}, {2, 3, 3}}; !slices.Equal(tp.find.hits, want) {
		t.Fatalf("行尾零宽命中不应铺满整行：%v", tp.find.hits)
	}
	tp.find.query, tp.find.re = "💻x", false
	tp.refreshFind()
	if want := []termHit{{0, 3, 6}, {2, 0, 3}}; !slices.Equal(tp.find.hits, want) {
		t.Fatalf("字面量命中应着色完整 emoji：%v", tp.find.hits)
	}
}

func TestTermSelectionKeepsWholeWideCell(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	tp := &termPanel{scr: fakeScreen("中X")}
	tp.sel = termSel{on: true, a: cellPos{0, 1}, b: cellPos{0, 1}}
	if got := a.rowDeco(tp, 0, 3).sel; got != [2]int{0, 2} || tp.selectedText() != "中" {
		t.Fatalf("从后半格选择应绘制并复制整个字：%v %q", got, tp.selectedText())
	}
	tp.sel.b.col = 100
	if got := a.rowDeco(tp, 0, 3).sel; got != [2]int{0, 3} {
		t.Fatalf("选区不应超出字符格：%v", got)
	}
}

func TestTermLinks(t *testing.T) {
	a, _ := demoIDE(t)
	tp := &termPanel{scr: fakeScreen("see https://docs.rs/axum/routing, ok", "error at src/router.rs:17:20 here", "version 1.2.3 and x.y")}
	if l := a.linkAt(tp, cellPos{0, 10}); l == nil || l.kind != "url" || l.target != "https://docs.rs/axum/routing" {
		t.Fatalf("URL 链接 %+v", l)
	}
	if l := a.linkAt(tp, cellPos{0, 1}); l != nil {
		t.Fatalf("普通文字不是链接 %+v", l)
	}
	l := a.linkAt(tp, cellPos{1, 15})
	if l == nil || l.kind != "file" || l.target != "src/router.rs" || l.line != 17 || l.col != 20 {
		t.Fatalf("文件链接 %+v", l)
	}
	if l := a.linkAt(tp, cellPos{2, 9}); l != nil {
		t.Fatalf("版本号不是链接 %+v", l)
	}
	// 打开文件链接:编辑器跳到那一行
	a.openLink(l)
	if tb := a.ide.cur(); tb == nil || tb.id != "src/router.rs" {
		t.Fatal("应在编辑器里打开 src/router.rs")
	}
}
