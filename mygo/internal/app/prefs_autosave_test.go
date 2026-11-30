package app

import (
	"testing"

	"gode/internal/prefs"
	"gode/internal/workspace"
)

func TestAutosaveOnFocusChangeAcrossPanes(t *testing.T) {
	const leftPath, rightPath = "left.txt", "right.txt"
	fs := workspace.NewMem("项目", map[string]string{leftPath: "左", rightPath: "右"})
	left := &ideTab{id: leftPath, path: leftPath}
	right := &ideTab{id: rightPath, path: rightPath}
	d := &ide{
		fs: fs, splitDir: 1, active: leftPath, active2: rightPath,
		tabs: []*ideTab{left}, tabs2: []*ideTab{right},
	}
	d.initFileText(left, "左", fileEncoding{})
	d.initFileText(right, "右", fileEncoding{})
	left.buf.Set("左侧修改")
	right.buf.Set("右侧修改")
	a := &App{ide: d, prefs: prefs.Memory()}
	a.prefs.Set(pEdAutosave, 2)
	check := func(path, want string) {
		t.Helper()
		if got, err := fs.Read(path); err != nil || got != want {
			t.Fatalf("%s 预期 %q，实际 %q，错误 %v", path, want, got, err)
		}
	}

	a.autosave()
	d.paneSel = 1
	a.autosave()
	check(leftPath, "左侧修改")
	check(rightPath, "右")

	d.paneSel = 0
	a.autosave()
	check(rightPath, "右侧修改")
}
