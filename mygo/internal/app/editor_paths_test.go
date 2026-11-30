package app

import (
	"os"
	"path/filepath"
	"testing"

	"gode/internal/vcs"
	"gode/internal/workspace"
)

func TestRelToProjResolvesSymlinkedRoot(t *testing.T) {
	app := New(Options{})
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skip("无法创建软链:", err)
	}
	app.proj = link
	realRoot, err := filepath.EvalSymlinks(link)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ input, want string }{
		{filepath.Join(link, "src", "a.go"), "src/a.go"},
		{filepath.Join(realRoot, "src", "a.go"), "src/a.go"},
		{realRoot, ""},
	} {
		if got, ok := app.underProj(item.input); !ok || got != item.want {
			t.Fatalf("underProj(%q)=%q, %t，期望 %q", item.input, got, ok, item.want)
		}
	}
}

func TestSyncTreeGitInvalidatesTreeCache(t *testing.T) {
	app := New(Options{})
	app.ide.listCache = map[string][]workspace.Entry{"": nil}
	app.ide.filesCache = []string{"a.go"}
	app.sc.changes = []vcs.Change{{Path: "new_test.go", Status: 'U'}}
	app.syncTreeGit()
	if app.ide.listCache != nil || app.ide.filesCache != nil {
		t.Fatal("出现新的改动文件后，树缓存应作废")
	}
	app.ide.listCache = map[string][]workspace.Entry{"": nil}
	app.syncTreeGit()
	if app.ide.listCache == nil {
		t.Fatal("路径集合不变时不该清缓存")
	}
}
