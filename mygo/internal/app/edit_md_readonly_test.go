package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

func TestMarkdownChapterPreview(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/guide.md", true)
	tab := a.ide.cur()
	const source = "[跳转](#快速-开始)\n\n## 快速 **开始**\n\n正文\n"
	tab.buf.Set(source)
	version := tab.buf.Version()
	tt.Frame()
	md := tab.md
	if !md.canEdit(tab) || md.doc == nil || mdAnchorParagraph(md.doc.Text(), "快速-开始") != 1 {
		t.Fatal("含章节链接的正文应可直接编辑和定位")
	}
	a.openDocumentLink(tab, "#快速-开始")
	tt.Frame()
	if a.mdSource(tab) || md.anchor != "" || tab.buf.Version() != version {
		t.Fatal("跳转章节应留在预览并保留原文")
	}
	md.doc.SetText(richtext.ParseMarkdown(strings.Replace(source, "正文", "新内容", 1)))
	a.mdWrite(tab, md)
	if got := tab.buf.String(); got != strings.Replace(source, "正文", "新内容", 1) {
		t.Fatalf("编辑正文时应保留章节链接和标题格式，得到 %q", got)
	}
	tab.st.ReadOnly = true
	version = tab.buf.Version()
	md.doc.SetText(richtext.ParseMarkdown("改动"))
	a.mdWrite(tab, md)
	if md.canEdit(tab) || tab.buf.Version() != version {
		t.Fatal("预览应遵守文件本身的只读权限")
	}
}
