package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestTreeSingleClickPreviewPreference(test *testing.T) {
	app := newFilterApp()
	tester := ui.NewTester(app.filesView, 300, 400)
	tester.Frame()
	if err := tester.Click("README.md"); err != nil {
		test.Fatal(err)
	}
	if tab := app.ide.cur(); tab == nil || tab.path != "README.md" || !tab.preview {
		test.Fatal("默认单击应打开预览标签")
	}
	app.prefs.Set(pTreePreview, false)
	if err := tester.Click("router.rs"); err != nil {
		test.Fatal(err)
	}
	if tab := app.ide.cur(); tab == nil || tab.path != "src/router.rs" || tab.preview || tab.pinned {
		test.Fatal("关闭预览后单击应打开普通标签")
	}
	if app.ide.tab("README.md") == nil {
		test.Fatal("打开普通标签不应替换已有预览")
	}
}

func TestEditedPreviewIsRetainedOnTabStrip(test *testing.T) {
	app, tester := demoIDE(test)
	app.ide.openFile("Cargo.toml", false)
	tab := app.ide.cur()
	if tab == nil || !tab.preview {
		test.Fatal("演示文件应以预览打开")
	}
	tab.buf.Edit(editor.Edit{Text: "# 未保存修改\n"})
	tester.Frame()
	if tab.preview || tab.pinned || !tab.dirty() {
		test.Fatal("绘制后应显示为未保存的普通标签")
	}
	if !tab.buf.Undo() {
		test.Fatal("应能撤销修改")
	}
	tester.Frame()
	if tab.preview || tab.dirty() {
		test.Fatal("撤销后应保留普通标签并清除未保存状态")
	}
}

func TestPreviewReplacementRetainsUnsavedEdits(test *testing.T) {
	model := newIDE()
	model.openFile("Cargo.toml", false)
	edited := model.cur()
	changed := "# 未保存修改\n" + edited.buf.String()
	edited.buf.Set(changed)
	model.openFile("src/main.rs", false)
	if model.tab("Cargo.toml") != edited || edited.preview || edited.buf.String() != changed {
		test.Fatal("未绘制标签条就切换文件，也应保留原缓冲区及修改")
	}
	if tab := model.cur(); tab == nil || tab.path != "src/main.rs" || !tab.preview {
		test.Fatal("下一个文件仍应打开为预览")
	}
	model.openFile("src/router.rs", false)
	if model.tab("src/main.rs") != nil || model.tab("Cargo.toml") != edited {
		test.Fatal("后续打开预览只应替换未修改的预览")
	}
}

func TestEditableDiffPreviewRetainsUnsavedEdits(test *testing.T) {
	model := newIDE()
	model.addDiffTab("diff:work", "src/router.rs", "", "旧内容\n", "新内容\n", false)
	edited := model.cur()
	edited.dv.Editable = true
	edited.dv.New.Edit(editor.Edit{Text: "未保存修改\n"})
	model.openFile("Cargo.toml", false)
	if model.tab("diff:work") != edited || edited.preview || !edited.dv.New.Modified() {
		test.Fatal("可编辑差异的未保存改动也不应被预览替换")
	}
}
