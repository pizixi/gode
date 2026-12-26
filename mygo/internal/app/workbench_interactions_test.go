package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

func TestWorkbenchRenamePreviewKeys(t *testing.T) {
	a, tt := demoIDE(t)
	tab := a.ide.cur()
	tab.st.GoTo(editor.Pos{Line: 22, Col: 4})
	a.focusEditor = tab
	tt.Frame()
	tt.Key(0, ui.KeyF2)
	tt.Frame()
	if !tt.HasText("重命名符号") {
		t.Fatal("F2 未打开浮层")
	}
	tt.Command("selectAll")
	tt.Type("canonical")
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if !a.pd.open || a.pd.okText != "应用修改" || strings.Contains(tab.buf.String(), "canonical") {
		t.Fatalf("预览失败：%s，%s", a.pd.title, a.ide.ov.input)
	}
	if err := tt.Click("应用修改"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if strings.Count(tab.buf.String(), "canonical") != 3 || !tab.buf.Undo() {
		t.Fatal("预览确认后应能一次撤销")
	}
}

func TestWorkbenchZenLayout(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.rightOpen = true
	a.ide.rightView = rightViewFiles
	saved := a.captureProjectLayout()
	a.toggleZen()
	tt.Frame()
	if a.ide.bottomOpen || a.ide.rightOpen || a.sideOpen || a.captureProjectLayout() != saved {
		t.Fatal("专注模式不应改写项目布局")
	}
	if err := tt.Click("退出专注"); err != nil {
		t.Fatal(err)
	}
	if a.zenLayout != nil || a.captureProjectLayout() != saved {
		t.Fatal("退出后没有恢复面板")
	}
}

func TestWorkbenchNestedFilesClick(t *testing.T) {
	a := New(Options{Demo: true})
	a.EditorDemo("tree-nesting:closed")
	tt := ui.NewTester(a.View, 1200, 780)
	tt.Frame()
	if err := tt.Click("展开关联文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("main_test.go") || a.ide.tab("src/main.go") != nil {
		t.Fatal("展开关联文件应只改变树的展开状态")
	}
	if err := tt.Click("main_test.go"); err != nil {
		t.Fatal(err)
	}
	if a.ide.cur() == nil || a.ide.cur().path != "src/main_test.go" {
		t.Fatal("应打开对应的测试文件")
	}
}

func TestWorkbenchMarkdownSplit(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("README.md", true)
	a.setMdMode(a.ide.cur(), false)
	tt.Frame()
	original := a.ide.cur().md
	if err := tt.Click("并排编辑 Markdown"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	source, preview := a.ide.curOn(0), a.ide.curOn(1)
	if a.ide.paneSel != 0 || preview == nil || source == preview || source.buf != preview.buf || !a.mdSource(source) || a.mdSource(preview) || !preview.md.canEdit(preview) {
		t.Fatal("两个分栏应共享正文，焦点仍在源码")
	}
	if original == nil || source.md != original {
		t.Fatal("只切换到源码时应保留仍可复用的排版")
	}
	source.buf.Set("# 标题\n\n实时预览测试")
	tt.Frame()
	if source.md != nil {
		t.Fatal("修改源码后应释放源码侧过期的排版")
	}
	if preview.md.ver != source.buf.Version() || preview.md.doc == nil || !strings.Contains(preview.md.doc.Text().String(), "实时预览测试") {
		t.Fatal("预览没有刷新")
	}
	preview.md.doc.SetText(richtext.ParseMarkdown("# 从预览编辑"))
	a.mdWrite(preview, preview.md)
	if source.buf.String() != "# 从预览编辑\n" {
		t.Fatal("预览修改应写回源码分栏")
	}
	a.closePane(1)
	if a.ide.cur() != source || !source.dirty() {
		t.Fatal("关闭预览不应关闭草稿")
	}
}

func TestWorkbenchBreakpointAndOutput(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/examples/completion.go", true)
	tab := a.ide.cur()
	a.focusEditor = tab
	tab.st.GoTo(editor.Pos{Line: 3})
	tt.Frame()
	tt.Key(0, ui.KeyF9)
	if lines := a.breakpoints[tab.path]; len(lines) != 1 || lines[0] != 4 {
		t.Fatalf("F9 应在第 4 行设置断点，实际 %v", lines)
	}
	tt.Key(0, ui.KeyF9)
	if len(a.breakpoints) != 0 {
		t.Fatal("F9 未移除断点")
	}
	a.EditorDemo("go-debug:paused")
	tt.Frame()
	if !tt.HasText("单步") || !tt.HasText("停止") {
		t.Fatal("调试暂停时应提供单步和停止入口")
	}
	if err := tt.Click("继续"); err != nil {
		t.Fatal(err)
	}
	if a.goTask != nil {
		t.Fatal("演示运行结束后应释放调试状态")
	}
}
