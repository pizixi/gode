package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestDirtyMemo(t *testing.T) {
	src := strings.Repeat("hello world\n", 2000)
	tab := &ideTab{buf: editor.NewBuffer(src), saved: src}
	if tab.dirty() || tab.dirty() || !tab.dirtyM.ok {
		t.Fatal("未修改的文档应记住比较结果")
	}
	tab.buf.Edit(editor.Edit{Start: 0, End: 1, Text: "H"})
	if !tab.dirty() {
		t.Fatal("同长度改动应为未保存")
	}
	tab.buf.Edit(editor.Edit{Start: 0, End: 1, Text: "h"})
	if tab.dirty() {
		t.Fatal("改回原文应不再未保存")
	}
	tab.buf.Edit(editor.Edit{Start: 0, End: 1, Text: "X"})
	tab.saved = tab.buf.String()
	if tab.dirty() {
		t.Fatal("保存后不该未保存")
	}
	tab.buf.Edit(editor.Edit{Start: 0, End: 0, Text: "abc"})
	if !tab.dirty() {
		t.Fatal("长度变了应为未保存")
	}
	tab.buf.Edit(editor.Edit{Start: 0, End: 3, Text: ""})
	tab.eol = eolCRLF
	if !tab.dirty() {
		t.Fatal("改行尾应为未保存")
	}
}

func BenchmarkDirtyBigFile(b *testing.B) {
	src := strings.Repeat("some line of source code here\n", 200000)
	tab := &ideTab{buf: editor.NewBuffer(src), saved: src}
	tab.dirty()
	for b.Loop() {
		tab.dirty()
	}
}
