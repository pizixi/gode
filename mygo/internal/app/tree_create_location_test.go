package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"gode/internal/workspace"
)

func restoredTreeForCreate(test *testing.T, selected, existingFile string, deferLists bool) (*App, *ui.Tester) {
	test.Helper()
	root := test.TempDir()
	if existingFile != "" {
		filename := filepath.Join(root, filepath.FromSlash(existingFile))
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			test.Fatal(err)
		}
		if err := os.WriteFile(filename, nil, 0o644); err != nil {
			test.Fatal(err)
		}
	}
	app := New(Options{})
	app.proj = root
	app.ide.useFS(workspace.NewWithExternal(workspace.NewOS(root)), nil, nil)
	app.applyProjectRuntime(projectRuntime{Project: root, TreeSel: selected, TreeOpen: []string{"cmd", "cmd/shicuo"}})
	if deferLists {
		app.ide.listAsync = func(string) {}
	}
	tester := ui.NewTester(app.filesView, 420, 350)
	tester.Frame()
	return app, tester
}

func TestTreeCreateExtensionlessNameOnEnter(test *testing.T) {
	for _, sample := range []struct{ name, selected, target string }{
		{name: "11", target: "11"},
		{name: "notes", selected: "src/保留.go", target: "src/notes"},
	} {
		test.Run(sample.name, func(test *testing.T) {
			app, tester := restoredTreeForCreate(test, sample.selected, "src/保留.go", false)
			clickTreeTool(test, app, tester, "新建文件")
			tester.Type(sample.name)
			tester.SetFocused(false)
			if app.fo.buf != sample.name || !app.fo.newEntry() {
				test.Fatal("窗口暂时失焦不能取消新建或丢弃文件名")
			}
			tester.SetFocused(true)
			if err := tester.Click("文件名"); err != nil {
				test.Fatal(err)
			}
			tester.Key(0, ui.KeyEnter)
			info, err := os.Stat(filepath.Join(app.proj, filepath.FromSlash(sample.target)))
			if err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
				test.Fatalf("应按原名在磁盘创建空文件 %q：%v，%v", sample.target, info, err)
			}
			tab := app.ide.cur()
			if app.fo.active() || app.ide.sel != sample.target || !tester.HasText(sample.name) || tab == nil || tab.path != sample.target || tab.preview || tab.buf == nil || langLabel(tab) != "纯文本" {
				test.Fatal("应选中可见的无后缀文件，并打开普通纯文本标签")
			}
		})
	}
}

func TestTreeCreateDuplicateNumericNameCanRetry(test *testing.T) {
	app, tester := restoredTreeForCreate(test, "", "11", false)
	clickTreeTool(test, app, tester, "新建文件")
	tester.Type("11")
	tester.Key(0, ui.KeyEnter)
	if !app.fo.active() || app.fo.buf != "11" || !tester.HasText("已存在同名") {
		test.Fatal("同名时应保留 11 并显示错误")
	}
	tester.Command("selectAll")
	tester.Type("12")
	tester.Key(0, ui.KeyEnter)
	if app.fo.active() || !hasPath(app, "11") || !hasPath(app, "12") || app.ide.sel != "12" {
		test.Fatal("改名重试应只创建新文件并选中它")
	}
}

func TestTreeCreateFromRestoredSelection(test *testing.T) {
	for _, sample := range []struct {
		title, selected, existing, parent, missing string
		folder                                     bool
	}{
		{title: "过期目录回到根", selected: "cmd/shicuo", missing: "cmd"},
		{title: "过期文件回到仍存在的父目录", selected: "cmd/shicuo/旧.go", existing: "cmd/保留.go", parent: "cmd", missing: "cmd/shicuo", folder: true},
		{title: "紧凑链中间层仍可新建", selected: "cmd/shicuo/已删除/旧.go", existing: "cmd/shicuo/only/保留.go", parent: "cmd/shicuo", missing: "cmd/shicuo/已删除"},
		{title: "有效目录不回退", selected: "cmd/shicuo", existing: "cmd/shicuo/保留.go", parent: "cmd/shicuo"},
		{title: "有效文件在同级新建", selected: "cmd/shicuo/保留.go", existing: "cmd/shicuo/保留.go", parent: "cmd/shicuo", folder: true},
	} {
		test.Run(sample.title, func(test *testing.T) {
			app, tester := restoredTreeForCreate(test, sample.selected, sample.existing, false)
			label := "新建文件"
			if sample.folder {
				label = "新建文件夹"
			}
			clickTreeTool(test, app, tester, label)
			if !app.fo.active() || app.fo.dir != sample.parent || tester.HasText("创建位置：") != (sample.missing != "") {
				test.Fatalf("输入行应位于 %q，只有回退时说明创建位置：%+v", sample.parent, app.fo)
			}
			const name = "新增项"
			tester.Type(name)
			tester.Key(0, ui.KeyEnter)
			info, err := os.Stat(filepath.Join(app.proj, filepath.FromSlash(sample.parent), name))
			if err != nil || info.IsDir() != sample.folder || app.fo.active() {
				test.Fatalf("应在显示的位置创建正确类型的条目：%v，%v", info, err)
			}
			if sample.missing != "" {
				if _, err := os.Stat(filepath.Join(app.proj, filepath.FromSlash(sample.missing))); !errors.Is(err, os.ErrNotExist) {
					test.Fatalf("不能复建已失效的目录 %q：%v", sample.missing, err)
				}
			}
		})
	}
}

func TestTreeCreateWaitsForFreshDirectoryListings(test *testing.T) {
	for _, sample := range []struct{ title, existing, parent string }{
		{title: "读取后仍存在", existing: "cmd/shicuo/保留.go", parent: "cmd/shicuo"},
		{title: "读取后确认已移除", existing: "cmd/保留.go", parent: "cmd"},
	} {
		test.Run(sample.title, func(test *testing.T) {
			const selected, name = "cmd/shicuo", "异步.txt"
			app, tester := restoredTreeForCreate(test, selected, sample.existing, true)
			clickTreeTool(test, app, tester, "新建文件")
			tester.Type(name)
			tester.Key(0, ui.KeyEnter)
			if !app.fo.active() || app.fo.buf != name || !tester.HasText("尚未创建") || tester.HasText("创建位置：") {
				test.Fatalf("目录未读完时应保留命名，不能宣布回退或提交：%+v", app.fo)
			}
			for _, dir := range []string{"", "cmd", selected} {
				if app.ide.listPend[dir] != nil {
					app.listDirAsync(dir)
					tester.Frame()
				}
			}
			if !app.fo.active() || app.fo.dir != sample.parent || app.fo.buf != name || tester.HasText("创建位置：") != (sample.parent != selected) {
				test.Fatalf("读取完应在实际位置保留原输入，等待确认：%+v", app.fo)
			}
			if _, err := os.Stat(filepath.Join(app.proj, filepath.FromSlash(sample.parent), name)); !errors.Is(err, os.ErrNotExist) {
				test.Fatal("定位结果返回不能替用户提交")
			}
			tester.Key(0, ui.KeyEnter)
			if _, err := os.Stat(filepath.Join(app.proj, filepath.FromSlash(sample.parent), name)); err != nil {
				test.Fatalf("确认后应创建文件：%v", err)
			}
		})
	}
}

func TestTreeCreateDirectoryDisappearsWhileNaming(test *testing.T) {
	const parent = "cmd/shicuo"
	app, tester := restoredTreeForCreate(test, parent, parent+"/existing.go", false)
	clickTreeTool(test, app, tester, "新建文件")
	tester.Type("new.go")
	oldPath := filepath.Join(app.proj, filepath.FromSlash(parent))
	if err := os.Rename(oldPath, oldPath+"-moved"); err != nil {
		test.Fatal(err)
	}
	tester.Key(0, ui.KeyEnter)
	if _, err := os.Stat(oldPath); !errors.Is(err, os.ErrNotExist) {
		test.Fatal("不能把已移走的目标目录重新创建")
	}
	if !app.fo.active() || app.fo.buf != "new.go" || app.fo.dir != "cmd" || !tester.HasText("创建位置：cmd") {
		test.Fatal("应保留名称，在仍存在的父目录等待用户再次确认")
	}
}
