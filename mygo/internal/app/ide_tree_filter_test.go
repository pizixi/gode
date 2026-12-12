package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"gode/internal/workspace"
)

func newFilterApp() *App {
	a := New(Options{Demo: true})
	a.ide.fs = workspace.NewMem("demo", map[string]string{
		"src/router.rs":         "a",
		"src/handlers/users.rs": "b",
		"src/handlers/mod.rs":   "c",
		"docs/guide.md":         "d",
		"README.md":             "e",
	})
	a.ide.listCache, a.ide.filesCache = nil, nil
	return a
}

func TestTreeFilterCompute(t *testing.T) {
	a := newFilterApp()
	d := a.ide
	visible := func(name string) bool {
		index, ok := d.fltResult.index[name]
		return ok && d.fltResult.rows[index].Path == name
	}
	d.fltOpen, d.flt = true, "users"
	d.fltCompute(a.treeFilterFiles())
	if d.fltResult.count != 1 || !visible("src/handlers/users.rs") || !visible("src/handlers") || !visible("src") {
		t.Fatalf("应只命中 users.rs 并带出祖先目录: %+v", d.fltResult)
	}
	if visible("README.md") || visible("src/router.rs") {
		t.Fatalf("不命中的文件不该显示: %v", d.fltResult.rows)
	}
	// 文件夹名命中 = 整个文件夹都留着
	d.flt = "handlers"
	d.fltCompute(a.treeFilterFiles())
	if d.fltResult.count != 2 || !visible("src/handlers/mod.rs") {
		t.Fatalf("目录名命中应留下其下全部文件: %v", d.fltResult.rows)
	}
	// 不区分大小写;带斜杠按整条路径
	d.flt = "READ"
	d.fltCompute(a.treeFilterFiles())
	if d.fltResult.count != 1 {
		t.Fatalf("应不区分大小写: %d", d.fltResult.count)
	}
	d.flt = "src/r"
	d.fltCompute(a.treeFilterFiles())
	if d.fltResult.count != 1 || !visible("src/router.rs") {
		t.Fatalf("带斜杠按路径匹配: %v", d.fltResult.rows)
	}
}

func TestTreeFilterNavigationAndRefresh(test *testing.T) {
	app := newFilterApp()
	desk := app.ide
	desk.fltOpen, desk.flt, desk.sel = true, ".rs", "README.md"
	step := func(direction int, want string) {
		test.Helper()
		app.treeFilterStep(direction)
		if desk.sel != want || desk.revealTo != want {
			test.Fatalf("期望选中并定位 %q，实际为 %q、%q", want, desk.sel, desk.revealTo)
		}
	}
	step(1, "src/handlers/mod.rs")
	first := &desk.fltResult.rows[0]
	step(-1, "src/router.rs")
	step(1, "src/handlers/mod.rs")
	step(1, "src/handlers/users.rs")
	desk.sel = "src"
	step(-1, "src/router.rs")
	if first != &desk.fltResult.rows[0] {
		test.Fatal("移动选中项不应重新构建结果")
	}
	desk.dropFileCatalog()
	desk.filesCache = []string{"src/new.rs", "src/other.rs", "src/last.rs"}
	step(1, "src/new.rs")
	desk.clearTreeFilter()
	if desk.fltResult.rows != nil || desk.fltResult.index != nil {
		test.Fatal("清空过滤后不应保留索引")
	}
}

func TestTreeFilterVirtualSelection(test *testing.T) {
	app := newFilterApp()
	for index := range 500 {
		app.ide.filesCache = append(app.ide.filesCache, "src/条目"+itoa(index)+".rs")
	}
	tester := ui.NewTester(app.filesView, 320, 360)
	app.toggleTreeFilter()
	app.ide.flt = "条目"
	tester.Frame()
	tester.Frame()
	if _, last := app.ide.treeList.Visible(); last >= 500 || !tester.HasText("条目0.rs") {
		test.Fatal("过滤长列表应从首项开始，且仅构建可见区域")
	}
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	tester.Frame()
	if app.ide.sel != "src/条目499.rs" || !tester.HasText("条目499.rs") {
		test.Fatal("过滤框中按向上应跳到末项并滚入视口")
	}
}

func TestTreeFilterRendersAndEmpty(t *testing.T) {
	a := newFilterApp()
	d := a.ide
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c) }, 300, 400)
	tt.Frame()
	if !tt.HasText("README.md") {
		t.Fatalf("未过滤时应显示全部: %v", tt.Texts())
	}
	a.toggleTreeFilter()
	d.flt = "users"
	tt.Frame()
	tt.Frame()
	if !tt.HasText("users.rs") || tt.HasText("README.md") || tt.HasText("router.rs") {
		t.Fatalf("过滤后只应留下命中项: %v", tt.Texts())
	}
	if !tt.HasText("1 项") {
		t.Fatalf("应显示命中数: %v", tt.Texts())
	}
	d.flt = "zzzz-none"
	tt.Frame()
	tt.Frame()
	if !tt.HasText("没有名称含「zzzz-none」的文件") {
		t.Fatalf("无命中应显示空态: %v", tt.Texts())
	}
	tt.Click("清空过滤")
	tt.Frame()
	tt.Frame()
	if d.flt != "" || !tt.HasText("README.md") {
		t.Fatalf("清空后应恢复完整的树: flt=%q %v", d.flt, tt.Texts())
	}
	a.toggleTreeFilter() // 收起
	if d.fltOpen || d.flt != "" {
		t.Fatal("收起应清空关键字")
	}
}

func TestTreeFilterFromMoreMenu(test *testing.T) {
	app := newFilterApp()
	tester := ui.NewTester(func(ctx *ui.Context) {
		ctx.SetMenuPresentation(ui.PopoverMenus)
		app.filesView(ctx)
	}, 320, 440)
	tester.Frame()
	chooseFilter := func(checked bool) {
		test.Helper()
		if err := tester.Click("更多操作"); err != nil {
			test.Fatal(err)
		}
		item, found := tester.AccessByRole(ui.RoleMenuItemCheckBox, "过滤文件")
		if !found || item.Checked != checked || item.KeyShortcuts != ui.ShortcutText(ui.Cmd, ui.KeyF) {
			test.Fatalf("过滤菜单项应显示对应勾选与平台快捷键：%+v", item)
		}
		if err := tester.ChooseMenuItem("过滤文件"); err != nil {
			test.Fatal(err)
		}
	}
	if tester.HasText("过滤文件") {
		test.Fatal("菜单关闭时工具栏不应单列过滤按钮")
	}
	chooseFilter(false)
	tester.Type("users")
	if app.ide.flt != "users" || !tester.HasText("1 项") || tester.HasText("README.md") {
		test.Fatal("菜单打开过滤后应能直接输入并缩小文件树")
	}
	if err := tester.Click("清空"); err != nil {
		test.Fatal(err)
	}
	tester.Type("missing")
	if app.ide.flt != "missing" || !tester.HasText("清空过滤") {
		test.Fatal("只清空关键词后应能继续输入并显示空态")
	}
	chooseFilter(true)
	if app.ide.fltOpen || app.ide.flt != "" || !tester.HasText("README.md") {
		test.Fatal("再次选择过滤应关闭并清空关键词，恢复原树")
	}
	tester.Key(ui.Cmd, ui.KeyF)
	tester.Type("guide")
	if app.ide.flt != "guide" {
		test.Fatal("菜单收起后文件树内的过滤快捷键应仍可用")
	}
	tester.Key(0, ui.KeyEscape)
	if app.ide.fltOpen || app.ide.flt != "" {
		test.Fatal("Esc 应关闭过滤并清空关键词")
	}
}
