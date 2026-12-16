package app

import (
	"testing"

	"gode/internal/workspace"
)

func TestCountGoTests(t *testing.T) {
	a := &App{ide: newIDE()}
	fs := workspace.NewMem("demo", map[string]string{
		"pkg/foo.go":      "package pkg\nfunc FooBar() {}\n",
		"pkg/foo_test.go": "package pkg\nfunc TestFooBar(t *testing.T) {}\nfunc TestOther(t *testing.T) {}\n",
	})
	a.ide.useFS(fs, nil, nil)
	if n := a.countGoTests("pkg/foo.go", "FooBar"); n != 1 {
		t.Fatalf("期望 1 个 TestFooBar, 得 %d", n)
	}
}

func TestLensCountsUseImmutableSnapshot(t *testing.T) {
	a := New(Options{Demo: true})
	a.ide.useFS(workspace.NewMem("项目", map[string]string{
		"foo.go":      "package foo\nfunc Foo(){}\nfunc Bar(){Foo()}\n",
		"foo_test.go": "package foo\nfunc TestFoo(){Foo()} // Foo()\n",
	}), nil, nil)
	a.ide.openFile("foo.go", true)
	tab := a.ide.cur()
	syms := a.ide.fileSyms(tab.path)
	index := a.ide.indexSnapshot()
	state := lensState{file: tab.path, last: 5}
	tab.buf.Set("package foo\nfunc Foo(){}\n")
	counts := state.collect(t.Context(), index, syms)
	if counts[1].refs != 2 || counts[1].tests != 1 || counts[2].refs != 0 {
		t.Fatal(counts)
	}
}
