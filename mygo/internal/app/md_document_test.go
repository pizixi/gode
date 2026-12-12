package app

import (
	"strings"
	"testing"

	"gode/internal/workspace"
)

func TestMarkdownNativeSectionsPreserveSource(test *testing.T) {
	const code = "````go title=demo\n\tfmt.Println(`:smile:`)\n\n```\n| not | a table |\n| --- | --- |\n<div>\n````\n"
	const body = "# 标题\n\n" + code + "\n说明\n\n| a | b |\n| - | - |\n| 1 | 2 |\n\n---\n\n> [!TIP]\n> 提示\n\n$x^2$\n"
	state := prepareMdState("guide.md", body, 1)
	if state.unsafe != "" || !state.hasTable || state.segsText() != body {
		test.Fatal("混排文档应无损分块，围栏内的 HTML 和表格不影响正文")
	}
	var codes, tables, other int
	for _, segment := range state.segs {
		switch {
		case segment.code:
			codes++
			if segment.native != code || segment.offset != strings.Index(body, code) {
				test.Fatal("语言、缩进和较短的反引号必须保留在同一块中")
			}
		case segment.table:
			tables++
		case segment.native != "":
			other++
		}
	}
	if codes != 1 || tables != 1 || other != 3 {
		test.Fatalf("区块数不符：代码 %d，表格 %d，分隔线、提示和公式 %d", codes, tables, other)
	}
}

func TestMarkdownWholeDocumentReferences(test *testing.T) {
	for _, source := range []string{
		"[跳转](#小节)\n\n## 小节\n",
		"见[文档][guide]\n\n~~~js\nconst t = `a`;\n~~~\n\n[guide]: ./guide.md\n",
		"正文[^1]\n\n[^1]: 脚注说明\n",
	} {
		state := prepareMdState("notes.md", source, 2)
		if state.unsafe == "" || state.reader == nil || state.reader.body != source {
			test.Fatal("跨块引用应在整篇原文中解析，不修改代码或链接文本")
		}
	}
}

func TestMarkdownRelativeImagesStayInOwningRoot(test *testing.T) {
	member := workspace.NewMem("项目甲", map[string]string{"assets/a b.svg": `<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8"/></svg>`})
	project := workspace.NewMulti("工作区", []workspace.Root{{Name: "项目甲", FS: member}, {Name: "项目乙", FS: workspace.NewMem("空", nil)}})
	load := mdDocumentImages(project, "项目甲/docs/说明.md")
	if src, err := load("../assets/a%20b.svg"); err != nil || src == nil {
		test.Fatalf("应相对文档加载图片：%v", err)
	}
	for _, invalid := range []string{"../../项目乙/logo.svg", "file:/absolute.svg", "https://example.org/a.svg", "//host/path", "%2fabsolute.svg"} {
		if _, err := load(invalid); err == nil {
			test.Errorf("不应自动读取 %s", invalid)
		}
	}
	rel, err := saveMdClipboardImage(member, "docs/说明.md", "docs/assets", []byte("示例"), ".png")
	if err != nil || !strings.HasPrefix(rel, "assets/") {
		test.Fatalf("插入的引用应相对文档，不是相对项目：%q %v", rel, err)
	}
}

func TestMarkdownCodeCardOpensItsSource(test *testing.T) {
	app, tester := demoIDE(test)
	app.ide.openFile("docs/guide.md", true)
	tab := app.ide.cur()
	app.setMdMode(tab, false)
	source := tab.buf.String()
	tester.Frame()
	if tab.md == nil || !tester.HasText("Rust") || !tester.HasText("复制") || tab.dirty() {
		test.Fatal("普通预览应直接显示语言和复制入口，不能写回文件")
	}
	if err := tester.Click("在源码中编辑此代码块"); err != nil {
		test.Fatal(err)
	}
	if !app.mdSource(tab) || tab.st.Cursor() != strings.Index(source, "```rust") || tab.buf.String() != source {
		test.Fatal("编辑代码应在原缓冲区定位到对应围栏")
	}
}
