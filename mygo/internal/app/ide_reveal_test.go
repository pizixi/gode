package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"gode/internal/workspace"
)

func TestActiveTreeFileDirFollowsEditorNotTreeSelection(test *testing.T) {
	primary := &ideTab{id: "api/src/main.go", path: "api/src/main.go"}
	secondary := &ideTab{id: "web/src/main.go", path: "web/src/main.go"}
	model := &ide{tabs: []*ideTab{primary}, active: primary.id, tabs2: []*ideTab{secondary}, active2: secondary.id, splitDir: 1, sel: "docs"}
	if dir := model.activeTreeFileDir(); dir != "api/src" {
		test.Fatalf("应提示主分栏文件的直属目录，得到 %q", dir)
	}
	model.paneSel = 1
	if dir := model.activeTreeFileDir(); dir != "web/src" || model.sel != "docs" {
		test.Fatalf("切换分栏应按完整路径切换目录提示，不改树选择：%q，%q", dir, model.sel)
	}
	for _, tab := range []*ideTab{
		{id: "README.md", path: "README.md"}, {id: "外部", path: "/outside/src/main.go"},
		{id: "差异", diff: true, path: primary.path}, {id: "图谱", virt: "graph", path: primary.path},
		model.untitledTab(1), nil,
	} {
		model.tabs2, model.active2 = nil, ""
		if tab != nil {
			model.tabs2, model.active2 = []*ideTab{tab}, tab.id
		}
		if dir := model.activeTreeFileDir(); dir != "" {
			test.Errorf("没有对应目录行的标签不应留下目录提示：%q", dir)
		}
	}
}

func TestAutoRevealExpandsAndSelectsOnce(t *testing.T) {
	a := New(Options{Demo: true})
	a.ide.openFile("src/handlers/users.rs", true)
	a.autoReveal()
	if a.ide.sel != "src/handlers/users.rs" || !a.ide.open["src"] || !a.ide.open["src/handlers"] {
		t.Fatalf("应展开并选中,sel=%q open=%v", a.ide.sel, a.ide.open)
	}
	// 用户自己折叠后,同一标签下不再被覆盖
	a.ide.open["src"] = false
	a.autoReveal()
	if a.ide.open["src"] {
		t.Fatal("同一标签只定位一次,不该再次展开")
	}
}

func TestAutoRevealOff(t *testing.T) {
	a := New(Options{Demo: true})
	a.prefs.Set("explorer.autoReveal", false)
	a.ide.openFile("src/handlers/users.rs", true)
	delete(a.ide.open, "src/handlers")
	a.autoReveal()
	if a.ide.open["src/handlers"] {
		t.Fatal("偏好关闭时不应自动展开")
	}
}

func TestCloseTabSynchronizesTreeSelection(test *testing.T) {
	app := newFilterApp()
	model := app.ide
	model.openFile("src/router.rs", true)
	model.openFile("src/handlers/users.rs", true)
	app.autoReveal()
	app.filesFocus = true
	app.closeCurTab()
	if model.sel != "src/router.rs" || model.revealTo != "" || app.filesFocus {
		test.Fatal("关闭选中文件后应选择新的当前文件并清除旧焦点")
	}
	app.autoReveal()
	app.closeCurTab()
	if model.sel != "" || model.revealed != "" || model.revealTo != "" || !model.open["src"] {
		test.Fatal("最后一个文件关闭后应清除高亮及待定位路径，保留目录展开状态")
	}
	model.openFile("src/handlers/users.rs", true)
	model.sel = "src"
	app.closeCurTab()
	app.autoReveal()
	if model.sel != "src" {
		test.Fatal("关闭文件不应清除独立选中的文件夹")
	}
}

func TestCloseTabKeepsFileSelectedInOtherPane(test *testing.T) {
	app := newFilterApp()
	model := app.ide
	model.openFile("src/router.rs", true)
	app.splitEditor(1)
	app.closeCurTab()
	if model.curOn(1) != nil || model.curOn(0) == nil || model.sel != "src/router.rs" {
		test.Fatal("文件还显示在另一组时应保留高亮")
	}
	app.closePane(0)
	if model.cur() != nil || model.sel != "" {
		test.Fatal("关闭最后显示文件的组后应清除高亮")
	}
}

func TestClosingTabReleasesSelectionAndLoad(test *testing.T) {
	app := newFilterApp()
	model := app.ide
	first := &ideTab{id: "main.go", path: "main.go"}
	closed := &ideTab{id: "diff:main.go", path: "main.go", diff: true}
	canceled := false
	closed.diffLoad = &diffLoadTask{cancel: func() { canceled = true }}
	model.tabs, model.active = []*ideTab{first, closed}, closed.id
	model.lastActive, model.diffSelTab = closed, closed
	model.closeEditorTab(closed)
	if !canceled || model.cur() != first || model.lastActive != nil || model.diffSelTab != nil {
		test.Fatal("关闭差异后应取消读取、清除行选择并保留普通文件")
	}
	for _, tab := range model.tabs[:cap(model.tabs)] {
		if tab == closed {
			test.Fatal("标签切片仍保留已关闭的差异")
		}
	}
}

func TestScrollRowIntoView(t *testing.T) {
	// 已可见:不动;在下方:滚到恰好露出并多留一行;在上方:回到上方并多留一行
	if y := scrollRowIntoView(100, 300, 150, 24); y != 100 {
		t.Fatalf("可见时不该滚动: %v", y)
	}
	if y := scrollRowIntoView(0, 300, 500, 24); y != 500+48-300 {
		t.Fatalf("下方行应滚入视口: %v", y)
	}
	if y := scrollRowIntoView(400, 300, 100, 24); y != 76 {
		t.Fatalf("上方行应滚回: %v", y)
	}
	if y := scrollRowIntoView(40, 0, 100, 24); y != 40 {
		t.Fatalf("视口未知时不动: %v", y)
	}
}

// 端到端:文件很多、视口很矮时,自动定位后目标行要滚进可见范围(滚动位置变大)。
func TestRevealScrollsTreeAfterOpen(t *testing.T) {
	files := map[string]string{}
	for i := 0; i < 40; i++ { // 文件夹排在文件前,所以用 40 个文件夹把目标挤到树的最下面
		files[fmt.Sprintf("d%02d/f.txt", i)] = "x"
	}
	a := New(Options{})
	a.ide.fs = workspace.NewMem("demo", files)
	a.ide.listCache, a.ide.filesCache = nil, nil
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c) }, 300, 260)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	a.ide.openFile("d39/f.txt", true)
	a.nav, a.sideOpen = "files", true
	for i := 0; i < 6; i++ {
		a.autoReveal()
		tt.Frame()
	}
	if a.ide.revealTo != "" {
		t.Fatalf("待滚动的行应已消费: %q", a.ide.revealTo)
	}
	if a.ide.treeSt.Y <= 0 {
		t.Fatalf("目标行在最下面,树应已滚动,Y=%v", a.ide.treeSt.Y)
	}
}
