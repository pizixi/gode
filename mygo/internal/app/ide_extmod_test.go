package app

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/workspace"
)

func TestExtmodParticipates(t *testing.T) {
	cases := []struct {
		tb   *ideTab
		want bool
	}{
		{nil, false},
		{&ideTab{path: "a.go", diff: true, buf: editorBuf("x")}, false},
		{&ideTab{path: "a.go", virt: "plan", buf: editorBuf("x")}, false},
		{&ideTab{path: "", buf: editorBuf("x")}, false},
		{&ideTab{path: "a.go", err: "fail"}, false},
		{&ideTab{path: "a.go", buf: editorBuf("x")}, true},
	}
	for _, c := range cases {
		if got := extmodParticipates(c.tb); got != c.want {
			t.Fatalf("participates %+v: got %v want %v", c.tb, got, c.want)
		}
	}
}

func editorBuf(s string) *editor.Buffer { return editor.NewBuffer(s) }

func TestExternalSaveConfirmsOriginalTab(t *testing.T) {
	fs := workspace.NewMem("项目", map[string]string{"a.txt": "磁盘版本", "b.txt": "另一个文件"})
	aTab := &ideTab{id: "a.txt", path: "a.txt"}
	bTab := &ideTab{id: "b.txt", path: "b.txt"}
	d := &ide{fs: fs, active: aTab.id, tabs: []*ideTab{aTab, bTab}}
	d.initFileText(aTab, "旧版本", fileEncoding{})
	d.initFileText(bTab, "另一个文件", fileEncoding{})
	aTab.buf.Set("编辑器版本")
	bTab.buf.Set("其他未保存的修改")
	d.extSetState(aTab.path, extChanged)
	a := &App{ide: d}
	if !a.extmodSaveIntercept() || a.pd.ok == nil {
		t.Fatal("保存冲突文件时应要求确认")
	}
	d.active = bTab.id
	a.pd.ok()
	if got, _ := fs.Read(aTab.path); got != "编辑器版本" || d.extmodStates[aTab.path] != extUnchanged {
		t.Fatalf("确认保存后磁盘内容 %q，状态 %d", got, d.extmodStates[aTab.path])
	}
	if got, _ := fs.Read(bTab.path); got != "另一个文件" || !bTab.dirty() {
		t.Fatalf("确认保存影响了其他标签，磁盘内容 %q，未保存 %t", got, bTab.dirty())
	}
}
