package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestMarkdownEditableLines(test *testing.T) {
	const source = "第一行\n**第二行**\n第三行\n\n> 引用\n> 续行\n\n- 清单\n  说明\n- 结束\n"
	state := prepareMdState("记录.md", source, 1)
	if state.doc == nil {
		test.Fatal("含段内换行的普通文档仍应可以直接编辑")
	}
	text := state.doc.Text()
	for _, lines := range []string{"第一行\u2028第二行\u2028第三行", "引用\u2028续行", "清单\u2028说明"} {
		if !strings.Contains(text.String(), lines) {
			test.Errorf("预览合并了行或重复了前缀：%q", text.String())
		}
	}
	serialized := mdEditedSource(text)
	updated := strings.Replace(serialized, "第一行", "新内容", 1)
	if got := mdPreserveBody(source, state.body, updated); got != strings.Replace(source, "第一行", "新内容", 1) {
		test.Fatalf("编辑后应保留原来的分行、段间空行与未改块：%q", got)
	}
}

func TestMarkdownMixedSegmentLines(test *testing.T) {
	const code = "```go\nfirst\nsecond\n```\n"
	const grid = "| 类型 | 内容 |\n| --- | --- |\n| 条目 | 值 |\n"
	const source = "第一行\n第二行\n\n" + code + "\n" + grid + "\n> [!TIP]\n> 提示一\n> 提示二\n"
	state := prepareMdState("手册.markdown", source, 1)
	if !state.hasTable || state.segsText() != source {
		test.Fatal("预览换行不能改变原始分段或表格")
	}
	var prose, alert, literal bool
	for _, segment := range state.segs {
		switch {
		case segment.doc != nil:
			prose = prose || strings.Contains(segment.doc.Text().String(), "第一行\u2028第二行")
		case segment.code:
			literal = segment.native == code && segment.offset == strings.Index(source, code)
		case segment.native != "":
			alert = strings.Contains(segment.native, "提示一  \n> 提示二")
		}
	}
	if !prose || !alert || !literal {
		test.Fatalf("分段预览不符：正文 %t，提示 %t，代码及其源码位置 %t", prose, alert, literal)
	}
}

func TestMarkdownReadPreviewLines(test *testing.T) {
	const source = "首行\r\n下一行  \r\n反斜线\\\r\n末行\r\n\r\n`行内\r\n代码`\r\n"
	reader := prepareMdReadPreview(mdStructure(source), false, nil)
	if reader == nil || reader.body != strings.Replace(source, "首行", "首行  ", 1) {
		test.Fatal("整篇排版只应转换普通段内换行，不改硬换行、空行或行内代码")
	}
	const mixed = "段首\n段尾\n\n<details><summary>展开</summary>\n\n## 小节\n\n行一\n行二\n\n</details>\n"
	reader = prepareMdReadPreview(mdStructure(mixed), false, nil)
	if reader == nil || reader.layout == nil || !strings.Contains(reader.body, "行一  \n> 行二") {
		test.Fatal("折叠段内部的换行也应保留")
	}
	doc := parser.Parse(reader.body)
	if reader.layout.anchor(doc, "小节") < 0 || len(reader.layout.details) != 1 {
		test.Fatal("多行正文后的章节和折叠段仍应可定位")
	}
	for _, tag := range reader.layout.details {
		if !tag.open {
			test.Fatal("跳转章节应能展开正确的折叠段")
		}
	}
}
