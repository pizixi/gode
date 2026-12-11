package app

import (
	"errors"
	"os"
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
		test.Fatalf("%s 的磁盘内容 %q，期望 %q，错误 %v", filename, data, want, err)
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

type replacementHookFS struct {
	workspace.FS
	onRead, onWrite func(string)
}

func (fs *replacementHookFS) Read(path string) (string, error) {
	text, err := fs.FS.Read(path)
	if fs.onRead != nil {
		fs.onRead(path)
	}
	return text, err
}

func (fs *replacementHookFS) Write(path, text string) error {
	if fs.onWrite != nil {
		fs.onWrite(path)
	}
	return fs.FS.Write(path, text)
}

func TestSearchReplaceEditsAndOpensDuringWrite(test *testing.T) {
	app, root := diskReplaceApp(test, map[string]string{"edit.txt": "路由", "open.txt": "路由"})
	fs := &replacementHookFS{FS: root}
	app.ide.useFS(fs, nil, nil)
	app.ide.openFile("edit.txt", true)
	draft := app.ide.cur()
	app.SetSearch("路由", "新路径", true)
	app.replaceAll()
	checkedSave := false
	fs.onWrite = func(path string) {
		if path == "edit.txt" {
			if checkedSave {
				return
			}
			checkedSave = true
			draft.buf.Set("写入期间的新草稿")
			if err := app.ide.saveTab(draft); !errors.Is(err, errReplacingFile) {
				test.Fatalf("手动保存不能与同批文件的写入竞争：%v", err)
			}
		} else {
			app.ide.openFile(path, true)
		}
	}
	confirmSearchPreview(test, app)
	checkReplaceDisk(test, root, "edit.txt", "新路径")
	checkReplaceDisk(test, root, "open.txt", "新路径")
	if draft.buf.String() != "写入期间的新草稿" || app.ide.canAutosave(draft) || app.ide.extmodStates[draft.path] != extChanged {
		test.Error("中途编辑的草稿应保留并暂停自动保存，不能反向覆盖替换结果")
	}
	if late := app.ide.tab("open.txt"); late == nil || late.buf.String() != "新路径" || late.dirty() {
		test.Error("中途打开的干净标签应与实际写入的版本一致")
	}
	if !strings.Contains(app.sr.replaceReport, "edit.txt：写入期间出现新的编辑，已保留草稿") || len(app.ide.replaceWrites) != 0 {
		test.Fatal("写入结束后应报告重叠的编辑并释放保存限制")
	}
}

func TestSearchReplaceStopBeforeWrite(test *testing.T) {
	app, root := diskReplaceApp(test, map[string]string{"first.txt": "路由", "middle.txt": "路由", "other.txt": "路由"})
	fs := &replacementHookFS{FS: root}
	app.ide.useFS(fs, nil, nil)
	app.SetSearch("路由", "新路径", true)
	app.replaceAll()
	fs.onRead = func(path string) {
		if path == "middle.txt" && app.sr.replaceTask != nil {
			app.sr.replaceTask.cancel()
		}
	}
	confirmSearchPreview(test, app)
	checkReplaceDisk(test, root, "first.txt", "新路径")
	checkReplaceDisk(test, root, "middle.txt", "路由")
	checkReplaceDisk(test, root, "other.txt", "路由")
	if app.sr.res.Total != 2 || app.sr.replaceReport != "已替换 1 处 · 已停止，剩余 2 个文件" {
		test.Fatalf("停止时已完成和未处理文件应如实统计：%s", app.sr.replaceReport)
	}
}

func TestSearchReplaceRechecksNextBatch(test *testing.T) {
	files := map[string]string{"z.txt": "路由"}
	for index := range replaceBatchFiles {
		files["f"+itoa(index)+".txt"] = "路由"
	}
	app, root := diskReplaceApp(test, files)
	fs := &replacementHookFS{FS: root}
	app.ide.useFS(fs, nil, nil)
	app.SetSearch("路由", "新路径", true)
	app.replaceAll()
	fs.onWrite = func(path string) {
		if path == "f0.txt" {
			app.ide.openFile("z.txt", true)
			app.ide.cur().buf.Set("后一批的本地草稿")
		}
	}
	confirmSearchPreview(test, app)
	checkReplaceDisk(test, root, "z.txt", "路由")
	if app.sr.res.Total != 1 || !strings.Contains(app.sr.replaceReport, "已替换 "+itoa(replaceBatchFiles)+" 处 · 跳过 1 个文件（1 处）") {
		test.Fatalf("后一批开始前要重新核对草稿：%s", app.sr.replaceReport)
	}
}

func TestSearchReplaceProtectsAbsoluteTab(test *testing.T) {
	const filename = "alias.txt"
	app, root := diskReplaceApp(test, map[string]string{filename: "路由"})
	app.ide.useFS(workspace.NewWithExternal(root), nil, nil)
	app.ide.openFile(root.Abs(filename), true)
	tab := app.ide.cur()
	app.SetSearch("路由", "新路径", true)
	app.replaceAll()
	confirmSearchPreview(test, app)
	checkReplaceDisk(test, root, filename, "新路径")
	if tab.buf.String() != "新路径" || tab.dirty() || app.ide.diskSnaps[tab.path].size != int64(len("新路径")) {
		test.Fatal("绝对路径打开的标签及磁盘快照也应随替换更新")
	}
	app.SetSearch("新路径", "下一版本", true)
	app.replaceAll()
	tab.buf.Set("本地版本")
	confirmSearchPreview(test, app)
	checkReplaceDisk(test, root, filename, "新路径")
	if !strings.Contains(app.sr.replaceReport, "alias.txt：有未保存的修改") {
		test.Fatal("绝对路径和项目相对路径指向同一文件时必须保护草稿")
	}
}

func TestSearchReplaceDemoEditing(test *testing.T) {
	app, tester := newTestApp(test)
	app.EditorDemo("search-replace:editing")
	tester.Frame()
	if !tester.HasText("磁盘上的 router.rs 已有新版本") || !strings.Contains(app.sr.replaceReport, "已保留草稿") || app.sr.res.Total != 3 {
		test.Fatalf("沙盒应提供替换与编辑重叠的可复现状态：%s", app.sr.replaceReport)
	}
}

func TestSearchReplaceSwitchProjectDuringRead(test *testing.T) {
	const name = "shared.txt"
	app, root := diskReplaceApp(test, map[string]string{name: "路由"})
	fs := &replacementHookFS{FS: root}
	app.ide.useFS(fs, nil, nil)
	app.SetSearch("路由", "新路径", true)
	app.replaceAll()
	next := workspace.NewMem("新项目", map[string]string{name: "新项目的路由"})
	fs.onRead = func(string) { app.switchProjectFS(next, nil, nil) }
	confirmSearchPreview(test, app)
	checkReplaceDisk(test, root, name, "路由")
	if text, _ := next.Read(name); text != "新项目的路由" || app.sr.replaceReport != "" || app.sr.replaceTask != nil || len(app.ide.replaceWrites) != 0 {
		test.Fatal("切换项目后，旧任务不能再写文件、发布报告或保留保存限制")
	}
}

func BenchmarkSearchReplacePlan(bench *testing.B) {
	var state searchState
	for index := range 200 {
		file := search.FileResult{Path: "src/file" + itoa(index) + ".txt"}
		for line := range 100 {
			file.Matches = append(file.Matches, search.Match{Path: file.Path, Line: line, End: 2, Text: "路由"})
		}
		state.res.Files = append(state.res.Files, file)
		state.res.Total += len(file.Matches)
	}
	for _, label := range []string{"全部", "忽略一处"} {
		bench.Run(label, func(bench *testing.B) {
			want := state.res.Total
			if label == "忽略一处" {
				file := state.res.Files[0]
				state.toggleIgnored(file.Matches[0])
				want--
			}
			bench.ReportAllocs()
			for bench.Loop() {
				if plan := state.replacePlan(nil); len(plan.files) != 200 || plan.count != want {
					bench.Fatal("替换范围不完整")
				}
			}
			clear(state.ignored)
		})
	}
}
