package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestMarkdownRepositoryDocumentsKeepNativeBlocks(test *testing.T) {
	for _, filename := range []string{"README.md", "AGENTS.md", "docs/dev-notes.md"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(filename)))
		if err != nil {
			test.Fatal(err)
		}
		source := strings.ReplaceAll(string(data), "\r\n", "\n")
		state := prepareMdState(filename, source, 1)
		if state.failed || !state.loaded {
			test.Fatalf("%s 无法排版", filename)
		}
		if state.reader == nil || state.largeTable {
			continue
		}
		blocks := func(text string) map[string]int {
			doc := parser.Parse(text)
			found := map[string]int{}
			for index := 1; index < doc.Len(); index++ {
				switch block := doc.Block(index); block.Kind {
				case parser.CodeBlock:
					found["代码："+block.Info()+"\n"+doc.Lines(index)]++
				case parser.Table:
					found["表格"]++
				}
			}
			return found
		}
		preview := blocks(state.reader.body)
		for key, count := range blocks(source) {
			if preview[key] < count {
				test.Fatalf("%s 的预览丢失了%s", filename, key)
			}
		}
	}
}

func TestMixedMarkdownFollowsStructureNotFilename(test *testing.T) {
	const body = `<DIV ALIGN="Center">

<h2 id="OnCall">
  <em>值班手册</em>
</h2>

请阅读[操作说明][ops]。

<p style="text-align: right">维护组</p>

回到居中。

</DIV>

普通段落。

<details><summary><b>值班</b> <i>步骤</i></summary>

[ops]: notes/操作.md "交接"

<details open><summary>更多</summary>

### 检查项

- [x] 已确认

</details>

</details>
`
	for _, name := range []string{"手册.md", "docs/v2/NOTES.markdown", "team/rules/project.mdc"} {
		state := prepareMdState(name, body, 1)
		if state.reader == nil || state.reader.layout == nil || state.segsText() != body {
			test.Fatalf("%s 应使用可编辑混排预览", name)
		}
		layout := state.reader.layout
		for text, align := range map[string]parser.Align{"值班手册": parser.AlignCenter, "维护组": parser.AlignRight, "回到居中": parser.AlignCenter, "普通段落": parser.AlignNone} {
			if pos := strings.Index(layout.body, text); pos < 0 || layout.alignAt(pos) != align {
				test.Fatalf("%s：%s 的对齐作用域不正确", name, text)
			}
		}
		doc := parser.Parse(layout.body)
		if heading := layout.anchor(doc, "值班手册"); len(layout.details) != 2 || heading < 0 || layout.anchor(doc, "OnCall") != heading {
			test.Fatal("应保留 HTML 标题的可见文字锚点和两个独立折叠段")
		}
		for _, tag := range layout.details {
			if tag.text != "值班 步骤" && tag.text != "更多" || tag.open != (tag.text == "更多") {
				test.Fatalf("summary 或 open 属性丢失：%q %t", tag.text, tag.open)
			}
		}
		found := false
		for index := range doc.Children(0) {
			for _, inline := range doc.Inlines(index) {
				if inline.Kind == parser.Link && inline.Dest == "notes/操作.md" && inline.Title == "交接" {
					local := parser.Parse(mdAlignedSource(doc, index))
					for _, link := range local.Inlines(1) {
						found = found || link.Kind == parser.Link && link.Dest == inline.Dest && link.Title == inline.Title
					}
				}
			}
		}
		if !found || layout.anchor(doc, "检查项") < 0 {
			test.Fatal("收起时仍应能解析外部段落的引用，并按章节打开祖先折叠段")
		}
		for _, tag := range layout.details {
			if !tag.open {
				test.Fatal("锚点所在的折叠段仍被隐藏")
			}
		}
	}
}

func TestMixedMarkdownLiteralAndFallback(test *testing.T) {
	const fence = "~~~~html\n<div align=right>\n<img src='example.svg'>\n</div>\n~~~~"
	const example = "行内 `<img src='literal.svg'>` 和转义的 \\<details>"
	const unknown = "<custom-widget><img src='unknown.svg'>保留文字</custom-widget>"
	const grid = "| 名称 | 说明 |\n| --- | --- |\n| a | <p align='right'>单元格</p> |"
	source := "<h3>指南</h3>\n\n" + fence + "\n\n" + example + "\n\n" + unknown + "\n\n" + grid + "\n\n<details>\n\n未闭合也不能吞掉余下内容。"
	layout := newMDHTMLLayout(mdStructure(source), nil)
	if layout == nil || len(layout.pictures) != 0 || len(layout.details) != 0 {
		test.Fatal("代码内容、未知容器和未闭合的折叠段不能生成控件")
	}
	for _, literal := range []string{fence, example, unknown, grid, "<details>", "未闭合也不能吞掉余下内容。"} {
		if !strings.Contains(layout.body, literal) {
			test.Fatalf("丢失原始内容：%s", literal)
		}
	}
}

func TestMixedMarkdownImageGroups(test *testing.T) {
	const source = `<p align=right>
<a href="manual.md"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="../night.svg 1x, ../night2.svg 2x">
  <img src="../day.svg" alt="电路图" width="60%">
</picture></a> <img src="https://media.example.net/status" alt="上线状态">
</p>`
	layout := newMDHTMLLayout(mdStructure(source), nil)
	if layout == nil {
		test.Fatal("未识别图片组")
	}
	doc := parser.Parse(layout.body)
	spans := doc.Inlines(1)
	if !mdPictureGroup(spans) || layout.alignAt(doc.Block(1).Start) != parser.AlignRight {
		test.Fatal("链接包图和独立图片应同排")
	}
	ctx := &mdImageContext{key: new(byte), document: "docs/v2/部署说明.md"}
	light, dark := mdRowImages(spans, layout, ctx, false), mdRowImages(spans, layout, ctx, true)
	if len(light) != 2 || light[0].picture.link != "manual.md" || light[0].picture.percent != 60 || light[0].key.src != "../day.svg" || dark[0].key.src != "../night.svg" || dark[0].key.backup != "../day.svg" {
		test.Fatal("应保留声明尺寸、链接、主题变体和默认图")
	}
	if dark[1].key.src != "" || dark[1].picture.alt != "上线状态" {
		test.Fatal("外部图片只展示替代文字，不应入加载队列")
	}
	for _, line := range []string{"[![工具](../图.svg)](guide.md)", "![发布状态](https://assets.example.com/icon)"} {
		if spans := parser.Parse(line).Inlines(1); !mdPictureGroup(spans) || len(mdRowImages(spans, nil, ctx, false)) != 1 {
			test.Fatal("普通 Markdown 图片不应依赖 HTML 容器或服务商")
		}
	}
	if mdPictureGroup(parser.Parse("文字和 ![图](a.svg) 混排").Inlines(1)) {
		test.Fatal("含正文的段落不应降级为图片组")
	}
	spans = parser.Parse("![一](a.svg)<br/>![二](b.svg)").Inlines(1)
	if !mdPictureGroup(spans) || !mdRowImages(spans, nil, ctx, false)[1].newLine {
		test.Fatal("连续图片应保留作者明确写出的换行")
	}
}

func TestMixedMarkdownPreservesCodeAndLargeTable(test *testing.T) {
	const htmlCode = "<pre><code class=\"language-go\">\tvalue := a &lt; b\n\n~~~\n</code></pre>"
	const table = "| 字段 | 说明 |\n| --- | --- |\n| id | 描述 |"
	doc := mdStructure("<details open><summary>记录</summary>\n\n" + htmlCode + "\n\n" + table + "\n\n</details>\n")
	preview := prepareMdReadPreview(doc, true, nil)
	parsed := mdStructure(preview.body)
	codeFound, tableFound := false, false
	for index := 1; index < parsed.Len(); index++ {
		block := parsed.Block(index)
		if block.Kind == parser.CodeBlock {
			codeFound = codeFound || block.Language() == "go" && parsed.Lines(index) == "\tvalue := a < b\n\n~~~\n"
			tableFound = tableFound || preview.tables[block.Start] == table
		}
	}
	if !codeFound || !tableFound {
		test.Fatal("折叠内的代码缩进、围栏样例与大表格定位必须保留")
	}
}

func TestMarkdownImageLoadingIsLocalAndBounded(test *testing.T) {
	app := &App{}
	calls := 0
	ctx := &mdImageContext{key: new(byte), document: "docs/guide.md", load: func(src string) (ui.ImageSource, error) {
		calls++
		if src == "../missing.svg" {
			return nil, errors.New("未找到变体")
		}
		if src != "../diagram.svg" {
			test.Fatalf("不应读取 %s", src)
		}
		return ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="12" height="8"><rect width="12" height="8"/></svg>`))
	}}
	key := ctx.pictureKey(mdPicture{src: "../diagram.svg", sources: []mdPictureSource{{scheme: "dark", src: "../missing.svg"}}}, true)
	now := time.Now()
	app.mdPictureEntry(ctx, key, false, now)
	app.mdPictures.jobs = mdPictureJobs
	app.mdPictureEntry(ctx, key, true, now)
	app.mdPictures.jobs = 0
	for _, denied := range []string{"https://cdn.example.com/a.png", "//server/share/a.jpg", "../../other/a.svg", "file:/a.svg"} {
		app.mdPictureEntry(ctx, ctx.pictureKey(mdPicture{src: denied}, false), true, now)
	}
	if calls != 0 {
		test.Fatal("远图、越界路径、屏外或繁忙时不应启动任务")
	}
	entry := app.mdPictureEntry(ctx, key, true, now)
	if entry == nil || entry.source == nil || entry.err != nil || !entry.ready || entry != app.mdPictureEntry(ctx, key, true, now) || calls != 2 || app.mdPictures.jobs != 0 {
		test.Fatal("变体失败应回退，重复显示应复用解码结果并释放任务名额")
	}
	if app.mdPictures.evict(now) || !app.mdPictures.evict(now.Add(2*time.Second)) || app.mdPictures.bytes != 0 {
		test.Fatal("缓存只淘汰不在使用的图片，并回收预算")
	}
}

func TestMarkdownPicturesReleasedPerPane(t *testing.T) {
	a, _ := demoIDE(t)
	a.ide.openFile("docs/embed.md", true)
	left := a.ide.cur()
	a.splitEditor(1)
	right := a.ide.cur()
	load := func(src string) (ui.ImageSource, error) {
		if src == "slow.svg" {
			a.closeEditorTab(left) // 模拟结果返回前用户已关闭最后一份预览。
		}
		return ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="12" height="8"><rect width="12" height="8"/></svg>`))
	}
	for _, tab := range []*ideTab{left, right} {
		md := a.mdEnsure(tab)
		a.mdDocumentOptionsAt(tab, md, 0)
		md.images.load = load
		key := md.images.pictureKey(mdPicture{src: "test.svg"}, false)
		if entry := a.mdPictureEntry(md.images, key, true, a.now()); entry == nil || entry.source == nil {
			t.Fatal("分栏预览未加载图片")
		}
	}
	ctx := left.md.images
	key := ctx.pictureKey(mdPicture{src: "test.svg"}, false)
	keep := a.mdPictures.entries[key]
	a.closeEditorTab(right)
	if keep == nil || a.mdPictures.entries[key] != keep || len(a.mdPictures.entries) != 1 || a.mdPictures.bytes != keep.bytes {
		t.Fatal("关闭右栏只能回收右侧预览的图片")
	}
	a.mdPictureEntry(ctx, ctx.pictureKey(mdPicture{src: "slow.svg"}, false), true, a.now())
	if len(a.mdPictures.entries) != 0 || a.mdPictures.bytes != 0 || a.mdPictures.jobs != 0 {
		t.Fatal("已关闭预览的解码结果不能再占用缓存或任务名额")
	}
}

func TestMarkdownFragmentAfterScroll(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/embed.md", true)
	tab := a.ide.cur()
	a.setMdMode(tab, false)
	tab.buf.Set(strings.Repeat("这段有一个 [引用][id]。\n\n", 200) + "[id]: guide.md\n")
	button := func() ui.Rect {
		tt.Frame()
		tt.Frame()
		for _, item := range tt.AccessAll() {
			if item.Name == "编辑此段" && item.Bounds.W > 10 && item.Bounds.H > 10 {
				return item.Bounds
			}
		}
		t.Fatal("可见段落缺少编辑入口")
		return ui.Rect{}
	}
	first := button()
	tt.Scroll(first.X-70, first.Y+160, 0, 1750)
	next := button()
	tt.ClickAt(next.X+next.W/2, next.Y+next.H/2)
	tt.Frame()
	if tab.md.fragment == nil || tab.md.fragment.offset == 0 {
		t.Fatal("滚动后应能编辑新出现的段落")
	}
}

func TestMarkdownDetailsOnlyChangesPreview(test *testing.T) {
	app, tester := demoIDE(test)
	app.ide.openFile("docs/embed.md", true)
	tab := app.ide.cur()
	app.setMdMode(tab, false)
	const source = "<details><summary>构建步骤</summary>\n\n展开后的正文\n\n</details>\n\n固定正文\n"
	tab.buf.Set(source)
	version := tab.buf.Version()
	tester.Frame()
	for step, expanded := range []bool{false, true, false} {
		editors := 0
		for _, label := range tester.Texts() {
			if label == "Markdown 文档" {
				editors++
			}
		}
		want := 1
		if expanded {
			want++
		}
		if editors != want || tab.buf.String() != source || tab.buf.Version() != version {
			test.Fatal("切换折叠不能改写缓冲区或影响后续正文")
		}
		if step < 2 {
			if err := tester.Click("构建步骤"); err != nil {
				test.Fatal(err)
			}
			tester.Frame()
		}
	}
}
