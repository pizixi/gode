package app

import (
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// 可恢复的列表和强调标记、段内软换行、引用前缀、围栏语言标注和分隔线都不提示。
func TestMdNormalizedIgnoresEquivalentSyntax(t *testing.T) {
	same := []string{
		"第一行\n第二行",
		"> 引用第一行\n> 引用第二行",
		"```sh\ncd mygo\n```",
		"---",
		"2. 第二项",
		"7) 自定义编号",
		"* 用星号的列表项",
		"+ [X] __完成__",
		"_斜体_ 和 ~删除线~",
		"浏览器打开 <http://localhost:8080>，然后登录。",
		"部署步骤见 **[手册](guide.md)**。",
		"阅读[指南](guide.md \"使用说明\")。",
		"区块标题「<工作区名>」与 node_modules、~28 个、[…]",
		"画布 ` ```canvas ` 围栏",
	}
	for _, s := range same {
		if mdBlockWouldNormalize(s) {
			t.Errorf("%q 内容不会变,不应算「会被规范化」", s)
		}
	}
	const source = "段一\n续行\n\n---\n\n```go\nx\n```\n"
	if got := mdSplitBodyBlocks(source).normalizedBlocks(richtext.ParseMarkdown(source)); got != 0 {
		t.Errorf("只含等价写法的文档应为 0,实际 %d", got)
	}
}

func TestMdPreviewCountsOnlyLossyBlocks(t *testing.T) {
	const list = "# 检查\n* __版本__\n* _平台_\n\n访问 <https://example.org>。\n\n参见 **[手册](guide.md)**。\n"
	const heading = "准备工作\n========\n\n"
	for _, tail := range []string{"", "\n| 项目 |\n| --- |\n| 文档 |\n"} {
		if state := prepareMdState("检查.md", list+tail, 1); state.failed || state.notes != 0 {
			t.Fatalf("能原样写回的列表不应提示，得到 %d", state.notes)
		}
		if state := prepareMdState("检查.md", heading+list+tail, 1); state.failed || state.notes != 1 {
			t.Fatalf("下划线标题仍可能改变写法，跨两行也只应计一次，得到 %d", state.notes)
		}
	}
}

// 序列化器把「**中文**:全角标点」整块写成 <strong> 时,换回 **;原文自己写的 <strong> 不动。
func TestMdFixMarks(t *testing.T) {
	if got := mdFixMarks("- **看门狗**:x", "- <strong>看门狗</strong>:x"); got != "- **看门狗**:x" {
		t.Errorf("应换回 **:%q", got)
	}
	if got := mdFixMarks("原文 <strong>a</strong>", "原文 <strong>a</strong>"); got != "原文 <strong>a</strong>" {
		t.Errorf("原文自带的标签不应被改:%q", got)
	}
	if mdBlockWouldNormalize("- **看门狗会记栈**:主线程停滞超过 400 ms,`diag.Watchdog` 每 100 ms 记一次。") {
		t.Error("加粗被序列化成 HTML 后换回,不应再算规范化")
	}
}
