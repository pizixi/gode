package app

import (
	"strings"
	"testing"
)

func TestCleanGitBaselineSeparatesOnEdit(t *testing.T) {
	a := newFilterApp()
	d := a.ide
	d.openFile("src/router.rs", true)
	tab := d.cur()
	head := tab.saved
	d.headOf = func(string) (string, bool) { return head, true }
	a.syncDiffBase(tab)
	if tab.st.DiffBase != tab.buf || len(a.overlayInfo(tab).git) != 0 {
		t.Fatal("未修改文件应共用缓冲区且没有标记")
	}
	a.splitEditor(1)
	other := d.cur()
	other.buf.Set("不同的内容")
	a.syncDiffBase(other)
	a.syncDiffBase(tab)
	base := tab.st.DiffBase
	if base == nil || base == tab.buf || base != other.st.DiffBase || base.String() != head || a.overlayInfo(tab).git[0] != '~' {
		t.Fatal("任一分栏开始编辑后，两组都应对照原来的 HEAD")
	}
	other.buf.Set("继续编辑")
	a.syncDiffBase(other)
	if other.st.DiffBase != base || base.String() != head {
		t.Fatal("继续编辑不应重建或改写基线")
	}
}

func TestGitMarksLargeFile(t *testing.T) {
	prefix, suffix := strings.Repeat("第一段\n", 4000), strings.Repeat("末段\n", 4000)
	head := prefix + "原文\n" + suffix
	for _, tc := range []struct {
		line string
		mark byte
	}{{"原文\n", 0}, {"新内容\n", '~'}, {"", '-'}, {"插入\n原文\n", '+'}} {
		got := gitMarks(head, prefix+tc.line+suffix)
		if got[4000] != tc.mark || len(got) > 1 {
			t.Fatalf("大文件局部修改 %q 应只标记对应行，得到 %d 条", tc.line, len(got))
		}
	}
}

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
