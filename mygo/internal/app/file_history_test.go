package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalHistoryRestore(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	const p = "示例.txt"
	if err := os.WriteFile(filepath.Join(project, p), []byte("原文\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a := New(Options{SessionHome: home})
	a.SetProject(project)
	a.ide.openFile(p, false)
	tab := a.ide.cur()
	tab.buf.Set("新版\n")
	a.saveCurrent()
	if tab.dirty() {
		t.Fatal("保存未完成")
	}
	a.history = newFileHistory(home)
	list := a.loadHistoryList(p)
	if len(list.entries) != 1 {
		t.Fatal("缺少上一版", list)
	}
	a.openHistoryEntry(list, list.entries[0], false)
	if d := a.ide.cur(); !d.diff || d.dvOld != "原文\n" || d.dvNew != "新版\n" {
		t.Fatal("历史对比版本错误")
	}
	a.openHistoryEntry(list, list.entries[0], true)
	if a.pd.ok == nil {
		t.Fatal("应先确认恢复")
	}
	a.pd.ok()
	if tab.buf.String() != "原文\n" || !tab.dirty() || !tab.buf.Undo() || tab.buf.String() != "新版\n" {
		t.Fatal("应在缓冲区恢复并支持撤销")
	}
	if disk, _ := a.ide.fs.Read(p); disk != "新版\r\n" {
		t.Fatal("确认前不应写盘", disk)
	}
}

func TestLocalHistoryBudgetAndDedup(t *testing.T) {
	h := newFileHistory(t.TempDir())
	now := time.Now()
	for i := range 30 {
		for range 2 {
			if err := h.write("A", "保存前", itoa(i), now.Add(time.Duration(i)*time.Minute)); err != nil {
				t.Fatal(err)
			}
		}
	}
	entries, err := h.list("A")
	if err != nil || len(entries) != historyPerPath {
		t.Fatal(len(entries), err)
	}
	if text, err := h.read(entries[0]); err != nil || text != "29" {
		t.Fatal(text, err)
	}
	if others, _ := h.list("B"); len(others) != 0 {
		t.Fatal("历史文件串用")
	}
	if err := os.WriteFile(filepath.Join(h.dir, entries[0].file), []byte("损坏"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.read(entries[0]); err == nil {
		t.Fatal("应拒绝损坏的历史")
	}
}
