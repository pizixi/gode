package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/workspace"
)

func TestDefinitionHoverUsesCursorWithoutLinkDecoration(test *testing.T) {
	const source = "package demo\n\nfunc New() {}\n\nfunc example() {\n\t名字 := New()\n}\n"
	app := New(Options{Demo: true})
	app.ide.useFS(workspace.NewMem("项目", map[string]string{"main.go": source}), nil, nil)
	app.ide.openFile("main.go", true)
	tab := app.ide.cur()
	app.attachEditor(tab)
	tester := ui.NewTester(func(ctx *ui.Context) {
		view := editor.View(ctx, tab.st).Fill()
		app.linkHover(ctx, tab, view)
	}, 380, 240)
	tester.Frame()
	if !tab.st.NoDefinitionLink || tab.st.NoDefinitionClick || tab.st.OnDefinition == nil {
		test.Fatal("只应关闭原生链接装饰，保留定义导航")
	}
	point := func(offset int) (float32, float32) {
		test.Helper()
		caret, ok := tab.st.Rect(offset)
		if !ok {
			test.Fatalf("字节 %d 应可见", offset)
		}
		return caret.X + 1, caret.Y + caret.H/2
	}
	start := strings.LastIndex(source, "New")
	x, y := point(start + 1)
	if word, off := definitionWordAt(tab, x, y); word != "New" || off != start {
		test.Fatalf("Tab 和宽字符后的方法应按实际位置命中：%q，%d", word, off)
	}
	tester.Move(x, y)
	tester.HoldModifiers(ui.Cmd)
	if !tab.definitionHover || tester.Cursor() != ui.CursorPointer {
		test.Fatal("按住跳转键悬停应只显示手型")
	}
	tester.Move(point(start + len("New")))
	if tab.definitionHover || tester.Cursor() == ui.CursorPointer {
		test.Fatal("移到方法名后的括号不应保留手型")
	}
	tester.Move(x, y)
	tester.HoldModifiers(0)
	if tab.definitionHover || tester.Cursor() == ui.CursorPointer {
		test.Fatal("松开修饰键应恢复文本指针")
	}
	tester.ClickAtWith(ui.Cmd, x, y)
	if tab.reveal == nil || tab.reveal[0] != 2 {
		test.Fatal("不画下划线也应能点击跳转到 New 的定义")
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
