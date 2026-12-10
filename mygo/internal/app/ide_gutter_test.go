package app

import (
	"strings"
	"testing"
)

func TestGitBaselineFollowsHeadAcrossPanes(test *testing.T) {
	var head string
	var found bool
	model := &ide{headOf: func(string) (string, bool) { return head, found }}
	app := &App{ide: model}
	const filename, current = "example.go", "package main\n"
	tab := &ideTab{id: filename, path: filename}
	model.initFileText(tab, current, fileEncoding{})
	model.addTab(tab)
	model.splitDir = 1
	app.openSharedInPane(1, tab)
	other := model.curOn(1)
	app.syncDiffBase(tab)
	if len(app.overlayInfo(tab).git) != 0 {
		test.Fatal("基线未到达时不应显示 Git 标记")
	}
	found = true
	app.syncDiffBase(tab)
	app.syncDiffBase(other)
	first := tab.st.DiffBase
	if first == nil || other.st.DiffBase != first || len(app.overlayInfo(tab).git) == 0 {
		test.Fatal("空文件也是有效的基线；到达后无需编辑就应更新两组标记")
	}
	head = current
	app.syncDiffBase(other)
	app.syncDiffBase(tab)
	second := tab.st.DiffBase
	clean := app.overlayInfo(tab)
	if second == first || other.st.DiffBase != second || len(clean.git) != 0 {
		test.Fatal("HEAD 更新后两组应共用新基线，清除旧标记")
	}
	head = strings.Clone(head)
	app.syncDiffBase(tab)
	if tab.st.DiffBase != second || app.overlayInfo(tab) != clean {
		test.Fatal("相同内容刷新后应继续复用基线和迷你地图")
	}
	found = false
	app.syncDiffBase(tab)
	if tab.st.DiffBase != nil || app.overlayInfo(tab).base != nil {
		test.Fatal("路径不在 HEAD 中时应清除基线")
	}
}
