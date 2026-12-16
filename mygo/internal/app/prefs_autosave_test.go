package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gode/internal/prefs"
	"gode/internal/workspace"
)

func TestDelayedSaveAfterSwitch(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte("旧版"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a := New(Options{Prefs: prefs.Memory()})
	a.ide.useFS(workspace.NewOS(dir), nil, nil)
	now := time.Now()
	a.SetClock(func() time.Time { return now })
	a.ide.openFile("a.txt", true)
	tab := a.ide.cur()
	tab.buf.Set("修改")
	if wait := a.autosave(); wait != 1500*time.Millisecond {
		t.Fatal(wait)
	}
	a.ide.openFile("b.txt", true)
	now = now.Add(2 * time.Second)
	a.autosave()
	if disk, err := a.ide.fs.Read(tab.path); err != nil || disk != "修改" || tab.dirty() {
		t.Fatal(disk, err)
	}
	tab.buf.Set("提交的快照")
	work := a.prepareTextSave(tab, false)
	tab.buf.Set("后续输入")
	work()()
	if tab.saved != "提交的快照" || !tab.dirty() || tab.buf.String() != "后续输入" {
		t.Fatal("保存覆盖了新编辑")
	}
	if err := a.ide.fs.Write(tab.path, "外部编辑"); err != nil {
		t.Fatal(err)
	}
	a.saveText(tab, false)
	if disk, _ := a.ide.fs.Read(tab.path); disk != "外部编辑" || a.ide.extmodStates[tab.path] != extChanged {
		t.Fatal("未检测到并发修改", disk)
	}
}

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

func TestAutosavePreservesDiskDuringExternalChange(t *testing.T) {
	for label, state := range map[string]extmodState{"外部修改": extChanged, "保留我的": extKeep, "磁盘删除": extDeleted, "保留标签": extOrphan} {
		t.Run(label, func(t *testing.T) {
			const p = "a.txt"
			fs := workspace.NewMem("项目", map[string]string{p: "磁盘版本"})
			tab := &ideTab{id: p, path: p}
			d := &ide{fs: fs, active: p, tabs: []*ideTab{tab}}
			d.initFileText(tab, "编辑器旧版本", fileEncoding{})
			tab.buf.Set("未保存的修改")
			tab.asVer, tab.asAt = tab.buf.Version(), time.Now().Add(-2*time.Second)
			d.extSetState(p, state)
			a := &App{ide: d, prefs: prefs.Memory()}
			check := func() {
				t.Helper()
				if got, err := fs.Read(p); err != nil || got != "磁盘版本" || !tab.dirty() {
					t.Fatalf("自动保存改变了版本：磁盘 %q，未保存 %t，错误 %v", got, tab.dirty(), err)
				}
			}
			a.autosave()
			check()
			a.prefs.Set(pEdAutosave, 2)
			d.active = ""
			a.autosave()
			check()
		})
	}
}
