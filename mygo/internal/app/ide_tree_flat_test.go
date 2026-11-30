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
