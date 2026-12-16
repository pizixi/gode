package app

import (
	"slices"
	"testing"

	"gode/internal/workspace"
)

func TestTreeLineCacheChangesWithExpandedDirectories(t *testing.T) {
	a := &App{ide: &ide{}}
	d := a.ide
	d.useFS(workspace.NewMem("p", map[string]string{"docs/readme.md": "", "src/main.go": ""}), nil, nil)
	d.open["docs"], d.open["src"] = true, false
	paths := func(lines []treeLine) []string {
		out := make([]string, 0, len(lines))
		for _, line := range lines {
			out = append(out, treeLinePath(line))
		}
		return out
	}
	before := a.treeLineCache()
	if got := paths(before); !slices.Equal(got, []string{"docs", "docs/readme.md", "src"}) {
		t.Fatalf("展开 docs 后树行不对：%v", got)
	}
	if cached := a.treeLineCache(); len(cached) != len(before) || &cached[0] != &before[0] {
		t.Fatal("展开状态相同应复用树行")
	}
	d.open["docs"], d.open["src"] = false, true
	if got := paths(a.treeLineCache()); !slices.Equal(got, []string{"docs", "src", "src/main.go"}) {
		t.Fatalf("展开数相同但目录不同，树行应更新：%v", got)
	}
}

func TestNestedFiles(t *testing.T) {
	a := New(Options{Demo: true})
	d := a.ide
	d.useFS(workspace.NewMem("目录", map[string]string{"main.go": "", "main_test.go": "", "solo_test.go": "", "User.tsx": "", "User.module.css": "", "User.test.tsx": ""}), nil, nil)
	if len(a.treeLineCache()) != 6 {
		t.Fatal("默认应平铺文件")
	}
	a.prefs.Set(pFileNesting, true)
	if len(a.treeLineCache()) != 3 {
		t.Fatal("应保留两个主文件和没有主文件的测试文件")
	}
	d.open["User.tsx"] = true
	if len(a.treeLineCache()) != 5 {
		t.Fatal("展开应显示样式和测试")
	}
	d.openFile("main_test.go", true)
	a.autoReveal()
	if len(a.treeLineCache()) != 6 || !d.open["main.go"] {
		t.Fatal("自动定位应展开关联文件")
	}
}
