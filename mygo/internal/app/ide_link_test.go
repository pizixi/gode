package app

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/workspace"
)

func TestDefinitionHoverUsesSingleNativeUnderline(test *testing.T) {
	const source = "package demo\n\ntype factory struct{}\nfunc (factory) New() int { return 1 }\n\nfunc example(app factory) {\n\t// 较长的注释在窄窗口下软换行，使后续代码的屏幕位置不同于逻辑行号乘以行高。\n\t名字 := app.New()\n}\n"
	const scale = 2
	app := New(Options{Demo: true})
	app.ide.useFS(workspace.NewMem("项目", map[string]string{"main.go": source}), nil, nil)
	app.ide.openFile("main.go", false)
	tab := app.ide.cur()
	tab.st.SoftWrap = true
	app.attachEditor(tab)
	var bounds ui.Rect
	tester := ui.NewTester(func(ctx *ui.Context) {
		ui.Column(ctx).Fill().Padding(7, 13).Children(func() {
			bounds = app.editorWithDefinitionLink(ctx, tab).Bounds()
		})
	}, 300, 320)
	tester.SetScale(scale)
	tester.Frame()
	if !tab.st.NoDefinitionLink || tab.st.NoDefinitionClick || tab.st.OnDefinition == nil {
		test.Fatal("未悬停时不应显示链接，但应保留定义导航")
	}
	caretAt := func(offset int) ui.Rect {
		test.Helper()
		caret, ok := tab.st.Rect(offset)
		if !ok {
			test.Fatalf("字节 %d 应可见", offset)
		}
		return caret
	}
	start := strings.LastIndex(source, "New")
	first, end := caretAt(start), caretAt(start+len("New"))
	comment := caretAt(strings.Index(source, "//"))
	if first.Y < comment.Y+1.5*comment.H || first.Y != end.Y {
		test.Fatal("示例中的 New 应完整显示在已软换行的注释下方")
	}
	middle := caretAt(start + 1)
	x, y := bounds.X+middle.X+1, bounds.Y+middle.Y+middle.H/2
	tester.Move(x, y)
	before := tester.Image()
	before.Pix = slices.Clone(before.Pix)
	tester.HoldModifiers(ui.Cmd)
	if !tab.definitionHover || tab.st.NoDefinitionLink || tester.Cursor() != ui.CursorPointer {
		test.Fatal("按住跳转键悬停方法时应显示原生链接与手型")
	}
	assertDefinitionUnderline(test, before, tester.Image(), ui.Rect{X: bounds.X + first.X, Y: bounds.Y + first.Y, W: end.X - first.X, H: first.H}, scale)
	for _, offset := range []int{start - 1, start + len("New")} {
		caret := caretAt(offset)
		tester.Move(bounds.X+caret.X+1, bounds.Y+caret.Y+caret.H/2)
		if tab.definitionHover || !tab.st.NoDefinitionLink || tester.Cursor() == ui.CursorPointer {
			test.Fatal("点号和括号不应保留链接装饰")
		}
	}
	tester.Move(x, y)
	tester.HoldModifiers(0)
	if tab.definitionHover || !tab.st.NoDefinitionLink || tester.Cursor() == ui.CursorPointer {
		test.Fatal("松开修饰键应清除下划线并恢复文本指针")
	}
	tester.ClickAtWith(ui.Cmd, x, y)
	if tab.reveal == nil || tab.reveal[0] != 3 {
		test.Fatal("点击应跳转到 New 的定义")
	}
	if app.ide.cur() != tab || len(app.ide.tabs) != 1 || !tab.preview || app.ide.filesCache != nil {
		test.Fatal("同文件跳转应原位定位，不固定预览、不新增标签、不枚举项目文件")
	}
}

func assertDefinitionUnderline(test *testing.T, before, after *image.RGBA, word ui.Rect, scale int) {
	test.Helper()
	left := int(math.Ceil(float64(word.X) * float64(scale)))
	right := int(math.Floor(float64(word.X+word.W) * float64(scale)))
	bottom := int(math.Ceil(float64(word.Y+word.H) * float64(scale)))
	changed := func(x, y int) bool { return before.RGBAAt(x, y) != after.RGBAAt(x, y) }
	strokeRows, lastRow := 0, -1
	for y := int(word.Y * float32(scale)); y < bottom; y++ {
		solid := true
		for x := left + 1; x < right-1; x++ {
			if !changed(x, y) {
				solid = false
				break
			}
		}
		if solid {
			if strokeRows > 0 && y != lastRow+1 {
				test.Fatal("方法名下不应出现第二条横线")
			}
			lastRow = y
			strokeRows++
			if y < bottom-4*scale || changed(left-2, y) || changed(right+1, y) {
				test.Fatalf("下划线应在字形下方且不越过 New 两端：像素行 %d，范围 %v", y, word)
			}
		}
	}
	if strokeRows == 0 || strokeRows > scale+1 {
		test.Fatalf("应只有一条覆盖整个方法名的细线，实际覆盖 %d 行物理像素", strokeRows)
	}
}

func TestLinkJumpableLocalOnly(t *testing.T) {
	a := New(Options{Demo: true})
	a.ide.openFile("src/router.rs", true)
	tb := a.ide.cur()
	w, _, _ := wordUnder(tb, tb.buf.Offset(editor.Pos{Line: 16, Col: 12}))
	if w == "" {
		t.Skip("演示文件第 17 行无单词")
	}
	off := tb.buf.Offset(editor.Pos{Line: 16, Col: 12})
	if !a.linkJumpable(tb, w, off) && len(a.ide.findDefs(w, tb.path)) > 0 {
		t.Fatalf("本地有定义的词应可跳转: %q", w)
	}
	if a.linkJumpable(tb, "not_a_real_symbol_xyz", off) {
		t.Fatal("无定义的词不应立即标为可跳转")
	}
}
