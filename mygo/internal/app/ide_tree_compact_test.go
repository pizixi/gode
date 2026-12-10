package app

import (
	"testing"

	"gode/internal/workspace"
)

func TestCompactTreeRowDoesNotSelectDescendants(test *testing.T) {
	line := treeLine{entry: workspace.Entry{Path: "api/src", Dir: true}, compact: true, tail: "api/src/only/b"}
	for _, dir := range []string{"api/src", "api/src/only", "api/src/only/b"} {
		if !line.represents(dir) {
			test.Errorf("紧凑行应代表显示出来的目录：%s", dir)
		}
	}
	for _, other := range []string{"", "api", "api/src/on", "api/src/only/bb", "api/src/only/b/child", "api/src/only/b/main.go", "web/src/only/b"} {
		if line.represents(other) {
			test.Errorf("选中 %q 不应同时选中紧凑目录行", other)
		}
	}
}

func TestCompactFolderTail(t *testing.T) {
	a, _ := demoIDE(t)
	tail, label, ok := a.ide.compactFolderTail("compact/only", "")
	if !ok || tail != "compact/only/a/b" || label != "only/a/b" {
		t.Fatalf("链尾=%q 标签=%q ok=%v", tail, label, ok)
	}
	tail, label, ok = a.ide.compactFolderTail("compact/only", "compact/only/a")
	if !ok || tail != "compact/only/a" || label != "only/a" {
		t.Fatalf("新建位置不应被紧凑链吞掉：链尾=%q 标签=%q", tail, label)
	}
	tail, _, ok = a.ide.compactFolderTail("src", "")
	if ok {
		t.Fatalf("src 下有多个子项,不应合并,得 %q", tail)
	}
}
