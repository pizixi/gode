package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWorkspaceStartPage(test *testing.T) {
	app := New(Options{})
	tester := ui.NewTester(app.View, 1000, 640)
	if !tester.HasText("开始编辑") || !tester.HasText("打开文件夹…") || !tester.HasText("打开终端") {
		test.Fatal("未打开项目时应显示起始页")
	}
	if err := tester.Click("打开终端"); err != nil {
		test.Fatal(err)
	}
	if !app.ide.bottomOpen || app.ide.bottomTab != "term" || len(app.ide.tps) != 0 {
		test.Fatal("没有项目时只应打开终端面板，不启动会话")
	}
	app.SetProject(test.TempDir())
	test.Cleanup(app.CloseTerminals)
	tester.Frame()
	if len(app.ide.tps) > 0 && app.ide.tps[0].t != nil {
		test.Fatal("收起中的面板不应启动新项目的终端")
	}
	if tester.HasText("开始编辑") || tester.HasText("打开终端") {
		test.Fatal("已有项目时空白编辑区不应显示起始页")
	}
}
