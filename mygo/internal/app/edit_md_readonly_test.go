package app

import "testing"

// 手动只读预览开关与自动只读判定。
func TestMarkdownManualReadOnly(t *testing.T) {
	a, tt := demoIDE(t)
	a.prefs.Set(pMdView, 0)
	a.ide.openFile("docs/guide.md", true)
	tt.Frame()
	tb := a.ide.cur()
	if tb.md == nil || tb.md.unsafe != "" || a.mdPreviewReadOnly(tb) {
		t.Fatal("普通文档进入预览后可以编辑")
	}
	a.toggleMdReadOnly(tb)
	if !tb.md.readOnly || !a.mdPreviewReadOnly(tb) {
		t.Fatalf("应进入手动只读:%+v", tb.md)
	}
	tt.Frame() // 只读视图走渲染分支,能出一帧不 panic
	a.toggleMdReadOnly(tb)
	if tb.md.readOnly || a.mdPreviewReadOnly(tb) {
		t.Fatal("再次切换应恢复可编辑")
	}

	a.ide.openFile("docs/embed.md", true)
	tt.Frame()
	emb := a.ide.cur()
	if emb.md.unsafe != "" || a.mdPreviewReadOnly(emb) {
		t.Fatalf("可投影 HTML 应进入可编辑混排预览:%+v", emb.md)
	}
	emb.md.readOnly = true
	if !a.mdPreviewReadOnly(emb) {
		t.Fatal("自动只读与手动标记都应锁定预览")
	}
}
