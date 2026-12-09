package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestEmptyTabStripDoubleClickCreatesUntitled(test *testing.T) {
	app := newFilterApp()
	model := app.ide
	model.useFS(model.fs, nil, nil)
	tester := ui.NewTester(app.etabs, 500, 120)
	tester.ClickAt(360, 12)
	if len(model.tabs) != 0 {
		test.Fatal("单击标签栏空位不应新建")
	}
	tester.ClickAt(360, 12)
	tab := model.cur()
	if len(model.tabs) != 1 || !tab.isUntitled() || tab.title() != "Untitled-1" || tab.hasEdits() {
		test.Fatal("左键双击标签栏空位应只新建一个空白标签")
	}
	tester.Advance(time.Second)
	tester.RightClickAt(360, 12)
	tester.RightClickAt(360, 12)
	if len(model.tabs) != 1 {
		test.Fatal("右键双击不应新建")
	}
	tester.Advance(time.Second)
	for range 2 {
		if err := tester.Click("Untitled-1"); err != nil {
			test.Fatal(err)
		}
	}
	if len(model.tabs) != 1 {
		test.Fatal("双击现有标签不应新建")
	}
}

func TestEmptyEditorDoubleClickCreatesAndFocusesUntitled(test *testing.T) {
	for _, mode := range []string{"项目", "未打开项目", "拆分组"} {
		test.Run(mode, func(test *testing.T) {
			app := newFilterApp()
			app.ide.bottomOpen = false
			var primary *ideTab
			switch mode {
			case "未打开项目":
				app.EditorDemo("closeall:welcome")
			case "拆分组":
				primary = app.newUntitled(0)
				app.splitEditor(1)
			}
			tester := ui.NewTester(app.View, 1000, 640)
			tester.ClickAt(840, 550)
			if app.ide.cur() != nil {
				test.Fatal("单击空白编辑区不应新建")
			}
			tester.ClickAt(840, 550)
			tab := app.ide.cur()
			if !tab.isUntitled() || (primary != nil && (app.ide.curOn(0) != primary || app.ide.paneSel != 1)) {
				test.Fatal("双击应在被点击的空白编辑器组中新建标签")
			}
			tester.Type("正文")
			if tab.buf.String() != "正文" {
				test.Fatal("新建标签后应直接聚焦正文")
			}
		})
	}
}

func TestUntitledInSplitGroupSavesInPlace(test *testing.T) {
	app := newFilterApp()
	model := app.ide
	model.useFS(model.fs, nil, nil)
	primary := app.newUntitled(0)
	model.splitDir = 1
	secondary := app.newUntitled(1)
	secondary.buf.Edit(editor.Edit{Text: "未保存的文字\n"})
	if model.curOn(0) != primary || model.cur() != secondary || primary.id == secondary.id || app.focusEditor != secondary {
		test.Fatal("应在目标组新建独立标签，并将焦点给新缓冲区")
	}
	if secondary.path != "" || model.canAutosave(secondary) || draftEligible(secondary) || len(captureEditor(model.tabs2, model.active2).Tabs) != 0 {
		test.Fatal("没有保存路径的标签不应参与自动保存或会话恢复")
	}
	buf := secondary.buf
	app.saveCurrent()
	text, err := model.fs.Read("Untitled-2.txt")
	if err != nil || text != "未保存的文字\n" || secondary.buf != buf || secondary.hasEdits() || secondary.isUntitled() || model.cur() != secondary {
		test.Fatal("首次保存应在原组用真实路径接管当前标签，并保留缓冲区")
	}
}

func TestUntitledClosePromptsOnlyWhenModified(test *testing.T) {
	app := newFilterApp()
	model := app.ide
	empty := app.newUntitled(0)
	app.askCloseEditorTab(empty)
	if model.tab(empty.id) != nil || app.pd.leave != nil {
		test.Fatal("没有修改的未命名标签应直接关闭")
	}
	edited := app.newUntitled(0)
	edited.buf.Edit(editor.Edit{Text: "待保存内容"})
	app.askCloseEditorTab(edited)
	if app.pd.leave == nil || model.cur() != edited {
		test.Fatal("修改过的未命名标签应等待关闭确认")
	}
	app.saveBeforeLeaving(app.pd.leave)
	text, err := model.fs.Read("Untitled-2.txt")
	if err != nil || text != "待保存内容" || model.tab(edited.id) != nil || app.pd.leave != nil {
		test.Fatal("保存并关闭应先保存内容，再关闭对应标签")
	}
}
