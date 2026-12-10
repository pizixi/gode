package app

import "testing"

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
