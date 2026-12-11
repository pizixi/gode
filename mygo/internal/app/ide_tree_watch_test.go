package app

import (
	"slices"
	"testing"

	"gode/internal/workspace"
)

func TestTreeChangeKeepsUnrelatedRootsAndRejectsStaleReads(test *testing.T) {
	app := New(Options{Demo: true})
	desk := app.ide
	for _, dir := range []string{"", "one/src", "one/src/nested", "one/src-old", "two/src"} {
		desk.cacheListing(dir, []workspace.Entry{{Name: "old", Path: dir + "/old"}})
	}
	read := &treeDirRead{}
	desk.listPend = map[string]*treeDirRead{"one/src": read}
	desk.treeChanged(map[string]bool{"one/src": true})
	if !read.dirty || len(desk.listCache) != 3 || desk.listCache["one/src-old"] == nil || desk.listCache["two/src"] == nil || desk.listLast["one/src/nested"] == nil {
		test.Fatal("通知应只使目标目录及其后代失效，保留上次列表和其他根")
	}
}

func TestTreeSyncRebuildsCachedRowsWithoutLosingState(test *testing.T) {
	app := New(Options{Demo: true})
	desk := app.ide
	desk.sel = "src/main.rs"
	has := func(want string) bool {
		return slices.ContainsFunc(app.treeLineCache(), func(line treeLine) bool { return line.entry.Path == want })
	}
	if has("src/draft.rs") {
		test.Fatal("演示项目不应预置临时文件")
	}
	app.EditorDemo("tree-sync:created")
	if !has("src/draft.rs") {
		test.Fatal("外部新建后应直接看到文件")
	}
	app.EditorDemo("tree-sync:renamed")
	if has("src/draft.rs") || !has("src/published.rs") {
		test.Fatal("改名后只应出现新名称")
	}
	app.EditorDemo("tree-sync:deleted")
	if has("src/published.rs") || desk.sel != "src/main.rs" || !desk.open["src"] {
		test.Fatal("删除后应移除旧行，保留选中和展开状态")
	}
}
