package app

import (
	"path"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"gode/internal/workspace"
)

func hasPath(a *App, p string) bool {
	_, err := a.ide.fs.Read(p)
	return err == nil
}

func clickTreeTool(t *testing.T, app *App, tester *ui.Tester, name string) {
	t.Helper()
	header, found := tester.Find(strings.ToUpper(app.ide.fs.Name()))
	if !found {
		t.Fatal("找不到文件树标题")
	}
	tester.Move(header.X+1, header.Y+header.H/2)
	button, found := tester.Find(name)
	if !found {
		t.Fatalf("悬停文件树标题后找不到「%s」", name)
	}
	tester.Move(button.X+button.W/2, button.Y+button.H/2)
	if err := tester.Click(name); err != nil {
		t.Fatal(err)
	}
}

func TestFileTreeToolbarNewFileFromCollapsedTree(t *testing.T) {
	app, tester := demoIDE(t)
	app.nav, app.sideOpen = "files", true
	app.ide.sel, app.ide.rootShut = "src/router.rs", true
	tester.Frame()
	clickTreeTool(t, app, tester, "新建文件")
	if app.ide.rootShut || app.fo.dir != "src" {
		t.Fatalf("应展开根目录，在所选文件旁新建：%+v", app.fo)
	}
	tester.Type("main.rs")
	tester.Key(0, ui.KeyEnter)
	if !app.fo.active() || !tester.HasText("已存在同名") {
		t.Fatalf("重名应保留输入并显示原因：%+v", app.fo)
	}
	tester.Command("selectAll")
	tester.Type("工具/路由.go")
	tester.Key(0, ui.KeyEnter)
	const target = "src/工具/路由.go"
	tab := app.ide.cur()
	if app.fo.active() || !hasPath(app, target) || app.ide.sel != target || tab == nil || tab.path != target || tab.preview {
		t.Fatalf("确认后应创建、选中并固定打开 %s", target)
	}
}

func TestFileTreeToolbarNewFolderFromFilteredTree(t *testing.T) {
	app, tester := demoIDE(t)
	app.nav, app.sideOpen = "files", true
	app.ide.sel, app.ide.flt, app.ide.fltOpen = "src", "router", true
	tester.Frame()
	if app.ide.fltResult.count == 0 {
		t.Fatal("新建前应有过滤结果")
	}
	clickTreeTool(t, app, tester, "新建文件夹")
	if app.ide.fltActive() || app.fo.dir != "src" {
		t.Fatalf("应在选中文件夹内显示输入行，不被过滤隐藏：%+v", app.fo)
	}
	if app.ide.fltResult.index != nil || app.ide.fltResult.rows != nil {
		t.Fatal("退出过滤开始新建时应释放结果索引，不应等待创建成功")
	}
	tester.Type("空目录")
	tester.Key(0, ui.KeyEnter)
	if entries, err := app.ide.fs.List("src/空目录"); app.fo.active() || err != nil || len(entries) != 0 {
		t.Fatalf("确认后应创建空文件夹：%v，%v", entries, err)
	}
}

func TestFileTreeToolbarRevealsOffscreenInput(t *testing.T) {
	app, tester := demoIDE(t)
	files := make(map[string]string)
	for index := range 160 {
		files["条目"+itoa(index)+".txt"] = ""
	}
	app.switchProjectFS(workspace.NewWithExternal(workspace.NewMem("长列表", files)), nil, nil)
	app.nav, app.sideOpen = "files", true
	app.ide.sel = "/外部/资料/说明.md"
	tester.Frame()
	firstRow, found := tester.Find("条目0.txt")
	if !found {
		t.Fatal("找不到长列表首项")
	}
	tester.Scroll(firstRow.X+1, firstRow.Y+firstRow.H/2, 0, 3000)
	if first, _ := app.ide.treeList.Visible(); first <= 0 {
		t.Fatal("新建前列表首行应已滚出视口")
	}
	clickTreeTool(t, app, tester, "新建文件")
	if first, _ := app.ide.treeList.Visible(); first != 0 || app.fo.dir != "" {
		t.Fatalf("选中项目外文件时应把根目录输入行滚进视口，首行=%d，目标=%q", first, app.fo.dir)
	}
	tester.Type("不应创建.txt")
	if app.fo.buf != "不应创建.txt" {
		t.Fatalf("滚入后应直接接收键盘输入，得到 %q", app.fo.buf)
	}
	tester.Key(0, ui.KeyEscape)
	if app.fo.active() || hasPath(app, "不应创建.txt") {
		t.Fatal("Esc 应关闭输入行且不创建文件")
	}
}

// 新建文件:右键菜单 → 行内输入 → ⏎;已存在时留着输入行并给原因,改名后成功,新文件在编辑器里打开。
func TestFileTreeNewFile(t *testing.T) {
	a, tt := demoIDE(t)
	a.nav, a.sideOpen = "files", true
	a.ide.open["src"] = true
	tt.Frame()
	if err := tt.RightClick("router.rs"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("新建文件…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.fo.kind != "new" || a.fo.dir != "src" {
		t.Fatalf("文件上右键新建应建在同级:%+v", a.fo)
	}
	// 与已有文件重名:输入行不关,显示原因
	a.fo.buf = "main.rs"
	a.commitFileOp()
	tt.Frame()
	if !a.fo.active() || !strings.Contains(a.fo.err, "已存在") || !tt.HasText("已存在同名") {
		t.Fatalf("重名应留着输入行并显示原因:%+v", a.fo)
	}
	// 非法名字
	a.fo.buf = ""
	a.commitFileOp()
	if a.fo.err == "" || !a.fo.active() {
		t.Fatal("空名字应报错")
	}
	// 改名成功;带子目录一起建
	a.fo.buf = "util/handlers.rs"
	a.commitFileOp()
	tt.Frame()
	if a.fo.active() || !hasPath(a, "src/util/handlers.rs") {
		t.Fatalf("应创建成功:%+v", a.fo)
	}
	if a.ide.cur() == nil || a.ide.cur().path != "src/util/handlers.rs" || a.ide.sel != "src/util/handlers.rs" {
		t.Fatal("新建的文件应在编辑器里打开并在树里选中")
	}
}

func TestFileTreeNewFolderAndEsc(t *testing.T) {
	a, tt := demoIDE(t)
	a.beginNew("src", true)
	tt.Frame()
	if !a.ide.open["src"] {
		t.Fatal("新建时文件夹应自动展开")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.fo.active() {
		t.Fatal("Esc 应取消")
	}
	a.beginNew("src", true)
	a.fo.buf = "handlers"
	a.commitFileOp()
	if !hasPath(a, "src/handlers") && len(a.ide.listing("src/handlers")) == 0 {
		// Mem 里空目录用 List 判断
		if _, err := a.ide.fs.List("src/handlers"); err != nil {
			t.Fatalf("文件夹应创建成功:%v", err)
		}
	}
}

// 重命名:已打开标签跟着改路径并保留未保存的修改;重名报错。
func TestFileTreeRename(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("src/router.rs", true)
	tb := a.ide.tab("src/router.rs")
	tb.buf.Set("// 改过\n" + tb.buf.String())
	a.beginRenameFile("src/router.rs")
	tt.Frame()
	if a.fo.buf != "router.rs" || a.fo.ext != ".rs" {
		t.Fatalf("输入框应预填完整文件名:%q ext=%q", a.fo.buf, a.fo.ext)
	}
	a.fo.buf = "main.rs"
	a.commitFileOp()
	if !strings.Contains(a.fo.err, "已存在") || !hasPath(a, "src/router.rs") {
		t.Fatalf("重名不能覆盖:%+v", a.fo)
	}
	a.fo.buf = "routes.rs"
	a.commitFileOp()
	tt.Frame()
	if hasPath(a, "src/router.rs") || !hasPath(a, "src/routes.rs") {
		t.Fatal("文件应改名")
	}
	nt := a.ide.tab("src/routes.rs")
	if nt == nil || nt != tb || a.ide.tab("src/router.rs") != nil || a.ide.active != "src/routes.rs" || !nt.dirty() {
		t.Fatalf("标签应跟着改路径且保留未保存修改:%v dirty=%v", nt, nt != nil && nt.dirty())
	}
}

// 回归:输入框里是完整文件名,改扩展名 / 去掉扩展名都按输入原样改,不再自动补回原扩展名
// (此前 router.rs → router.md 会变成 router.md.rs)。
func TestFileTreeRenameChangesExtension(t *testing.T) {
	a, tt := demoIDE(t)
	a.beginRenameFile("src/router.rs")
	tt.Frame()
	a.fo.buf = "router.md"
	a.commitFileOp()
	tt.Frame()
	if !hasPath(a, "src/router.md") || hasPath(a, "src/router.md.rs") || hasPath(a, "src/router.rs") {
		t.Fatal("改扩展名应得到 router.md")
	}
	a.beginRenameFile("src/router.md")
	tt.Frame()
	a.fo.buf = "router"
	a.commitFileOp()
	tt.Frame()
	if !hasPath(a, "src/router") || hasPath(a, "src/router.md") {
		t.Fatal("应能去掉扩展名")
	}
}

// 删除:确认框写明文件夹里的文件数,确认后关掉受影响的标签。
func TestFileTreeDelete(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("src/router.rs", true)
	a.askDelete("src", true)
	tt.Frame()
	if a.pd.kind != "confirm" || !strings.Contains(a.pd.title, "连同里面的") || !strings.Contains(a.pd.body, "演示数据") {
		t.Fatalf("文件夹删除确认文案不对:%q / %q", a.pd.title, a.pd.body)
	}
	a.pd.ok()
	toast := a.toast // Frame 会清掉提示,先取
	tt.Frame()
	if a.ide.tab("src/router.rs") != nil || hasPath(a, "src/router.rs") {
		t.Fatal("删除后标签应关闭、文件应不在")
	}
	if !strings.Contains(toast, "已移除") {
		t.Fatalf("toast=%q", toast)
	}
}

// F2 在文件树有选中项时可进入重命名(不必先打开编辑器标签)。
func TestFileTreeF2Rename(t *testing.T) {
	a, tt := demoIDE(t)
	a.nav, a.sideOpen = "files", true
	for _, tb := range append([]*ideTab(nil), a.ide.tabs...) {
		a.closeWsTab(tb.id)
	}
	a.ide.sel = "src/router.rs"
	a.filesFocus = true
	tt.Frame()
	tt.Key(0, ui.KeyF2)
	tt.Frame()
	if a.fo.kind != "rename" || a.fo.path != "src/router.rs" {
		t.Fatalf("F2 应进入重命名:%+v", a.fo)
	}
}

// 工作区顶层文件夹没有重命名 / 删除;新建建在主文件夹里。
func TestFileTreeMultiRootTop(t *testing.T) {
	a, tt := newTestApp(t)
	a.ActivateWorkspace("ws-fullstack")
	tt.Frame()
	if !a.multiRoot() {
		t.Fatal("应先打开带有主文件夹的演示工作区")
	}
	a.beginNew("", false)
	if a.fo.dir != a.repos[0].name {
		t.Fatalf("多根时顶层新建应落在主文件夹:%q", a.fo.dir)
	}
}

func TestRightTreeContextCreate(test *testing.T) {
	for _, sample := range []struct {
		title, hit, action, kind, parent string
		collapsed                        bool
	}{
		{"目录内", "docs", "新建文件…", "new", "docs", false},
		{"文件同级", "router.rs", "新建文件夹…", "newdir", "src", false},
		{"项目标题", "DEMO", "新建文件…", "new", "", false},
		{"列表空白", "", "新建文件…", "new", "", false},
		{"折叠后的空白", "", "新建文件夹…", "newdir", "", true},
	} {
		test.Run(sample.title, func(test *testing.T) {
			app := newFilterApp()
			app.nav, app.sideOpen = "search", false
			app.openRightFiles()
			app.ide.open["src"] = true
			app.ide.rootShut = sample.collapsed
			tester := ui.NewTester(func(ctx *ui.Context) {
				ctx.SetMenuPresentation(ui.PopoverMenus)
				app.shortcuts(ctx)
				app.rightFileTree(ctx)
			}, 400, 420)
			tester.Frame()
			app.ide.sel = "src/handlers/users.rs"
			if sample.hit == "" {
				tester.RightClickAt(120, 390)
			} else if err := tester.RightClick(sample.hit); err != nil {
				test.Fatal(err)
			}
			if err := tester.ChooseMenuItem(sample.action); err != nil {
				test.Fatal(err)
			}
			tester.Type("右键新建")
			if app.fo.kind != sample.kind || app.fo.dir != sample.parent || app.fo.buf != "右键新建" || app.sideOpen || app.nav != "search" {
				test.Fatalf("应在右键目标命名，不改变左栏：%+v", app.fo)
			}
			tester.Key(0, ui.KeyEnter)
			if app.fo.active() || app.ide.sel != path.Join(sample.parent, "右键新建") {
				test.Fatalf("应创建并选中新条目，实际选中：%q", app.ide.sel)
			}
		})
	}
}

func TestTreeRootContextChoosesWorkspaceFolder(test *testing.T) {
	app, tester := newTestApp(test)
	app.ActivateWorkspace("ws-fullstack")
	app.openRightFiles()
	tester.Frame()
	if err := tester.RightClick(strings.ToUpper(app.ws.Name)); err != nil {
		test.Fatal(err)
	}
	root := app.repos[1].name
	if err := tester.ChooseMenuItem("新建文件…", root); err != nil {
		test.Fatal(err)
	}
	if app.fo.kind != "new" || app.fo.dir != root {
		test.Fatalf("应在指定的工作区文件夹命名：%+v", app.fo)
	}
	tester.Key(0, ui.KeyEscape)
	if app.fo.active() {
		test.Fatal("取消不应保留命名行")
	}
}
