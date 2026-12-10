package app

import (
	"maps"
	"testing"

	"gode/internal/workspace"
)

type creationCountingFS struct {
	*workspace.Mem
	lists map[string]int
	reads int
}

func (fs *creationCountingFS) List(dir string) ([]workspace.Entry, error) {
	fs.lists[dir]++
	return fs.Mem.List(dir)
}

func (fs *creationCountingFS) Read(path string) (string, error) {
	fs.reads++
	return fs.Mem.Read(path)
}

func TestTreeCreateReusesUnrelatedListings(t *testing.T) {
	app := New(Options{Demo: true})
	fs := &creationCountingFS{Mem: workspace.NewMem("项目", map[string]string{"docs/guide.md": ""}, "src"), lists: make(map[string]int)}
	model := app.ide
	model.useFS(fs, nil, func(string) (string, bool) {
		t.Fatal("创建空文件不应同步读取 Git HEAD")
		return "", false
	})
	docs := model.listing("docs")
	model.listing("")
	clear(fs.lists)
	old := &treeDirRead{}
	model.listPend["src"] = old
	app.beginNew("src", false)
	app.fo.buf = "sub/main.go"
	app.commitFileOp()
	if !maps.Equal(fs.lists, map[string]int{"src/sub": 1, "src": 1}) || fs.reads != 0 {
		t.Fatalf("应只读取发生变化的目录，不读新文件：目录=%v，读文件次数=%d", fs.lists, fs.reads)
	}
	if cached := model.listing("docs"); len(cached) != 1 || &cached[0] != &docs[0] {
		t.Fatal("应保留无关的目录缓存")
	}
	if !old.obsolete || len(model.listCache["src"]) != 1 || model.listCache["src"][0].Path != "src/sub" {
		t.Fatal("应使用创建后的父目录快照，作废正在读取的旧快照")
	}
	current := model.listCache["src"]
	app.listDirAsync("src")
	if &model.listCache["src"][0] != &current[0] || model.listPend["src"] != nil {
		t.Fatal("旧快照完成时不得覆盖新目录内容")
	}
	if tab := model.cur(); tab == nil || tab.buf == nil || tab.buf.Len() != 0 || app.focusEditor != tab || model.sel != "src/sub/main.go" {
		t.Fatal("普通新文件应选中并直接聚焦空的文本缓冲区")
	}
	app.beginNew("", false)
	app.fo.buf = "table.csv"
	app.commitFileOp()
	if tab := model.cur(); tab == nil || tab.viewer != "table" || tab.vw == nil || fs.reads != 0 {
		t.Fatal("表格新文件应继续使用查看器，不在构建标签时读盘")
	}
}

func TestTreeCreateWithExistingOrphanTab(t *testing.T) {
	for _, edited := range []bool{false, true} {
		app := New(Options{Demo: true})
		const target = "recreated.txt"
		fs := workspace.NewMem("项目", map[string]string{target: "原内容"})
		model := app.ide
		model.useFS(fs, nil, nil)
		model.openFile(target, false)
		tab := model.cur()
		if err := fs.Remove(target); err != nil {
			t.Fatal(err)
		}
		model.extSetState(target, extOrphan)
		if edited {
			tab.buf.Set("保留草稿")
		}
		app.beginNew("", false)
		app.fo.buf = target
		app.commitFileOp()
		if model.cur() != tab || tab.preview || len(model.tabs) != 1 {
			t.Fatal("同路径重建应使用原标签，不应增加重复标签")
		}
		if edited && (tab.buf.String() != "保留草稿" || model.extmodStates[target] != extChanged) {
			t.Fatal("同路径重建不能丢弃草稿，应保留外部版本提示")
		}
		if !edited && (tab.buf.Len() != 0 || model.extmodStates[target] != extUnchanged) {
			t.Fatal("干净标签应直接显示新空文件，不应继续报告文件被删除")
		}
	}
}
