package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/workspace"
)

func TestMarkdownNativeSectionsPreserveSource(test *testing.T) {
	const code = "````go title=demo\n\tfmt.Println(`:smile:`)\n\n```\n| not | a table |\n| --- | --- |\n<div>\n````\n"
	const body = "# 标题\n\n" + code + "\n说明\n\n| a | b |\n| - | - |\n| 1 | 2 |\n\n---\n\n> [!TIP]\n> 提示\n\n$x^2$\n"
	state := prepareMdState("guide.md", body, 1)
	if state.failed || !state.hasTable || state.segsText() != body {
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
		"见[文档][guide]\n\n~~~js\nconst t = `a`;\n~~~\n\n[guide]: ./guide.md\n",
		"正文[^1]\n\n[^1]: 脚注说明\n",
	} {
		state := prepareMdState("notes.md", source, 2)
		if state.reader == nil || state.reader.body != source || state.segsText() != source || !state.segs[0].markup {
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

func TestMarkdownCodeBlockIsEditableInPreview(test *testing.T) {
	app, tester := demoIDE(test)
	app.ide.openFile("docs/guide.md", true)
	tab := app.ide.cur()
	app.setMdMode(tab, false)
	source := tab.buf.String()
	tester.Frame()
	if tab.md == nil || !tester.HasText("Rust") || tester.HasText("在源码中编辑此代码块") || tab.dirty() {
		test.Fatal("预览应直接显示可编辑代码块，不应提供源码跳转按钮或提前写回文件")
	}
	if tab.buf.String() != source {
		test.Fatal("代码块尚未保存时不应改写原缓冲区")
	}
	const fence = "~~~rust title=example.rs\n"
	const tail = "~~~\n\n后面的段落\n"
	tab.buf.Set(fence + "let n = 1;\n" + tail)
	tester.Frame()
	code := tab.md.segs[0].codeEdit
	if code == nil || code.view.Buffer.Language() != editor.LanguageNamed("rust") || code.view.Theme.Tokens[editor.TokenKeyword].Color != app.tk.SynKw {
		test.Fatal("可编辑围栏应使用 Rust 词法器和当前主题的关键字颜色")
	}
	const body = "\tlet n = 1;\n\n\tlet next = n + 1;\n"
	code.view.Buffer.Set(body)
	tester.Frame()
	if tab.buf.String() != fence+body+tail {
		test.Fatal("代码高亮和编辑应保留围栏参数及后续段落")
	}
	version := tab.buf.Version()
	if err := tester.Click("复制"); err != nil {
		test.Fatal(err)
	}
	tester.Frame()
	if tester.Clipboard() != body || tab.buf.Version() != version || app.mdSource(tab) {
		test.Fatal("编辑态复制应保留完整代码和缩进，排除围栏，并保持当前视图和文档版本")
	}
}

func TestMarkdownLanguageEdit(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/guide.md", true)
	tab := a.ide.cur()
	a.setMdMode(tab, false)
	const front = "---\ntitle: 示例\n---\n"
	const tail = "\n\tlet x = 1;\n\n~~~~\n\n后文\n\n```js\nalert(1)\n```"
	const src = front + "~~~~  rust  title=a.rs" + tail
	tab.buf.Set(src)
	tt.Frame()
	md := tab.md
	first, last := md.segs[0], md.segs[len(md.segs)-1]
	code := first.codeEdit
	before := last.offset
	a.mdSetCodeLanguage(tab, md, first, "python")
	if tab.buf.String() != front+"~~~~  python  title=a.rs"+tail || last.offset != before+2 || md.ver != tab.buf.Version() {
		t.Fatal("应只修改语言并同步相邻区块的位置")
	}
	if code == nil || first.codeEdit != code || code.view.Buffer.Language() != editor.LanguageNamed("python") {
		t.Fatal("切换语言应复用编辑器并立即切换高亮")
	}
	a.mdSetCodeLanguage(tab, md, first, "")
	if tab.buf.String() != front+"~~~~  text  title=a.rs"+tail || code.view.Buffer.Language() != nil {
		t.Fatal("纯文本应保留附加属性并关闭高亮")
	}
	a.mdSetCodeLanguage(tab, md, last, "custom-lang")
	if !strings.HasSuffix(tab.buf.String(), "```custom-lang\nalert(1)\n```") || !tab.buf.Undo() || tab.buf.String() != front+"~~~~  text  title=a.rs"+tail {
		t.Fatal("后续区块应能独立修改和撤销")
	}
	version := tab.buf.Version()
	a.mdSetCodeLanguage(tab, md, first, "go")
	if tab.buf.Version() != version {
		t.Fatal("过期的分栏不应覆盖其他修改")
	}
}

func TestMarkdownFenceBoundaries(t *testing.T) {
	for _, sample := range []struct{ raw, lang string }{
		{"```\n```", ""},
		{"  ~~~~ {.go #a}\n  x\n  ~~~~", "go"},
		{"```js{1,3} title=test\nx\n```", "js"},
		{"~~~title=demo\n~~~", ""},
	} {
		f, ok := mdParseFence(sample.raw)
		if !ok || sample.raw[f.langStart:f.langEnd] != sample.lang {
			t.Errorf("语言范围错误 %q", sample.raw)
		}
	}
	const raw = "~~~md\n原文\n~~~"
	f, _ := mdParseFence(raw)
	edit := f.bodyEdit(raw, "~~~~\n")
	if got := raw[:edit.Start] + edit.Text + raw[edit.End:]; got != "~~~~~md\n~~~~\n~~~~~" {
		t.Fatalf("应同步加长外层围栏，得到 %q", got)
	}
	if _, ok := mdParseFence("````go\nx\n```"); ok {
		t.Fatal("不能修改未闭合围栏")
	}
	if choices := mdLanguageOptions("py"); len(choices) == 0 || choices[0].name != "Python" || len(mdLanguageOptions("go bad")) > 0 {
		t.Fatal("别名应优先匹配，输入多个标记时禁止提交")
	}
}
