package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gode/internal/search"
	"gode/internal/workspace"
)

func TestReplaceOneNoSelection(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a", FakeLights: true})
	sel := -1
	a.sr.list.Selected = &sel
	a.replaceOne()
}

func TestReplaceOneNeedsMatchRow(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a", FakeLights: true})
	a.sr.rows = []srow{{n: 1}}
	sel := 0
	a.sr.list.Selected = &sel
	a.replaceOne()
	a.sr.rows = []srow{{match: &search.Match{Path: "x", Line: 1, Col: 0}}}
	a.sr.list.Selected = &sel
	a.replaceOne()
}

func diskReplaceApp(test *testing.T, files map[string]string) (*App, *workspace.OS) {
	test.Helper()
	root := workspace.NewOS(test.TempDir())
	for name, text := range files {
		if err := os.WriteFile(root.Abs(name), []byte(text), 0o600); err != nil {
			test.Fatal(err)
		}
	}
	app := New(Options{Demo: true})
	app.ide.useFS(root, nil, nil)
	app.SetSearch("路由", "新路径", true)
	return app, root
}

func confirmSearchPreview(test *testing.T, app *App) {
	test.Helper()
	if !app.pd.open || app.pd.kind != "confirm" || app.pd.okText != "执行替换" || app.pd.ok == nil {
		test.Fatal("应先显示替换预览")
	}
	apply := app.pd.ok
	app.closeProjDlg()
	apply()
}

func checkReplaceDisk(test *testing.T, root *workspace.OS, filename, want string) {
	test.Helper()
	data, err := os.ReadFile(root.Abs(filename))
	if err != nil || string(data) != want {
		test.Fatalf("%s 的磁盘内容 %q，期望 %q，错误 %v", filepath.Base(filename), data, want, err)
	}
}

func TestSearchReplaceWritesOnlyConfirmedHitsOnDisk(test *testing.T) {
	const filename = "mixed.txt"
	const original = utf8Mark + "前路由 路由\r\n路由\r路由\n"
	const expected = utf8Mark + "前新路径 路由\r\n新路径\r新路径\n"
	app, root := diskReplaceApp(test, map[string]string{filename: original})
	app.ide.openFile(filename, true)
	first := app.ide.cur()
	app.splitEditor(1)
	second := app.ide.cur()
	app.sr.toggleIgnored(app.sr.res.Files[0].Matches[1])
	app.replaceAll()
	checkReplaceDisk(test, root, filename, original)
	app.cancelProjDlg()
	if app.pd.open || app.sr.replaceReport != "" {
		test.Fatal("取消预览不应执行替换")
	}
	checkReplaceDisk(test, root, filename, original)
	app.replaceAll()
	confirmSearchPreview(test, app)
	checkReplaceDisk(test, root, filename, expected)
	if first == second || first.buf != second.buf || first.dirty() || second.dirty() || first.buf.String() != "前新路径 路由\n新路径\n新路径\n" {
		test.Fatal("两个分栏应保持同一份干净的、与落盘文本一致的缓冲区")
	}
	if app.sr.res.Total != 1 || len(app.sr.res.Files) != 1 || app.sr.replaceReport != "已替换 3 处 · 已忽略 1 处" {
		test.Fatalf("重搜应恰好剩下 1 处，实际 %d，报告：%s", app.sr.res.Total, app.sr.replaceReport)
	}
	remaining := app.sr.res.Files[0].Matches[0]
	if remaining.Text != "前新路径 路由" || remaining.Col != 5 || remaining.End != 7 {
		test.Fatalf("剩余命中应使用替换后的字符列：%+v", remaining)
	}
}

func TestSearchReplaceRechecksDirtyAndDiskChangesAtConfirmation(test *testing.T) {
	app, root := diskReplaceApp(test, map[string]string{"dirty.txt": "路由\n", "stale.txt": "旧路由\n", "ready.txt": "路由\n"})
	app.ide.openFile("dirty.txt", true)
	app.replaceAll()
	app.ide.cur().buf.Set("未保存的草稿")
	if err := os.WriteFile(root.Abs("stale.txt"), []byte("更新：路由 路由\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	confirmSearchPreview(test, app)
	checkReplaceDisk(test, root, "dirty.txt", "路由\n")
	checkReplaceDisk(test, root, "stale.txt", "更新：路由 路由\n")
	checkReplaceDisk(test, root, "ready.txt", "新路径\n")
	for _, message := range []string{"已替换 1 处 · 跳过 2 个文件（2 处）", "dirty.txt：有未保存的修改", "stale.txt：文件在搜索后已变化"} {
		if !strings.Contains(app.sr.replaceReport, message) {
			test.Errorf("报告缺少 %q：%s", message, app.sr.replaceReport)
		}
	}
	if app.sr.res.Total != 3 || app.ide.cur().buf.String() != "未保存的草稿" || !app.ide.cur().dirty() {
		test.Fatal("应按磁盘重新搜索，不覆盖本地草稿")
	}
}

func TestSearchReplaceIgnoredSingleAndStalePreview(test *testing.T) {
	app, root := diskReplaceApp(test, map[string]string{"a.txt": "路由\n"})
	match := app.sr.res.Files[0].Matches[0]
	app.sr.toggleIgnored(match)
	selected := 1
	app.sr.list.Selected = &selected
	app.replaceOne()
	app.replaceAll()
	checkReplaceDisk(test, root, "a.txt", "路由\n")
	if app.pd.open {
		test.Fatal("全部已忽略时没有可确认的替换")
	}
	app.sr.toggleIgnored(match)
	app.replaceAll()
	app.sr.repl = "改过的替换文字"
	confirmSearchPreview(test, app)
	checkReplaceDisk(test, root, "a.txt", "路由\n")
	app.replaceOne()
	checkReplaceDisk(test, root, "a.txt", "改过的替换文字\n")
}

func TestSearchRefreshKeepsOnlyVersionedIgnores(test *testing.T) {
	app, root := diskReplaceApp(test, map[string]string{"a.txt": "路由\n", "b.txt": "路由\n"})
	for _, file := range app.sr.res.Files {
		app.sr.toggleIgnored(file.Matches[0])
	}
	if err := os.WriteFile(root.Abs("b.txt"), []byte("路由\n不同版本"), 0o600); err != nil {
		test.Fatal(err)
	}
	app.runSearch(true)
	for _, file := range app.sr.res.Files {
		if app.sr.isIgnored(file.Matches[0]) != (file.Path == "a.txt") {
			test.Fatalf("忽略标记的文件版本不符：%s", file.Path)
		}
	}
	app.SetSearch("路", "替换", true)
	if len(app.sr.ignored) != 0 {
		test.Fatal("新查询不能继承旧查询的忽略位置")
	}
}
