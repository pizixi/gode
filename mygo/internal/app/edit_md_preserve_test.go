package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

func TestMdPatchFenceLangs(t *testing.T) {
	orig := "# t\n\n```rust\nfn main() {}\n```\n"
	neu := "# t\n\n```\nfn main() {}\n```\n"
	out := mdPatchFenceLangs(orig, neu)
	if !strings.Contains(out, "```rust") {
		t.Fatalf("应补回 rust 标注,got:\n%s", out)
	}
}

func TestMdPreserveRoundTrip(t *testing.T) {
	orig := "---\na: 1\n---\n```go\nx\n```\n"
	neu := "---\na: 1\n---\n```\ny\n```\n"
	got := mdPreserveRoundTrip(orig, neu)
	if !strings.Contains(got, "```go") {
		t.Fatalf("whole doc preserve: %q", got)
	}
}

func TestMdPreserveBodyOnlyChangedBlock(t *testing.T) {
	orig := "# 快速开始\n\n第一段:设计稿先行。\n\n第二段:先改这一\n段。\n\n第三段:段内硬换行\n仍在本段。\n\n```rust\nfn main() {}\n```\n\n- 用 * 列表\n"
	sp := mdSplitBodyBlocks(orig)
	// 模拟只改第二段
	newDoc := strings.Replace(orig, "第二段:先改这一\n段。", "第二段:先改预览里这一段。", 1)
	// 文档序列化会规范化列表符等,但 merge 应保留未改块
	ser := richtext.ParseMarkdown(newDoc).Markdown()
	got := mdPreserveBody(orig, sp, ser)
	if !strings.Contains(got, "第一段:设计稿先行。") {
		t.Fatalf("第一段应原样保留:\n%s", got)
	}
	if !strings.Contains(got, "段内硬换行\n仍在本段。") {
		t.Fatalf("第三段硬换行应保留:\n%s", got)
	}
	if !strings.Contains(got, "```rust") {
		t.Fatalf("代码块语言应保留:\n%s", got)
	}
	if !strings.Contains(got, "- 用 * 列表") {
		t.Fatalf("列表符应保留:\n%s", got)
	}
	if !strings.Contains(got, "先改预览里这一段") {
		t.Fatalf("第二段应更新:\n%s", got)
	}
}

func TestMdSplitBodyBlocksListStar(t *testing.T) {
	body := "- 用 * 混排\n"
	sp := mdSplitBodyBlocks(body)
	if len(sp.parts) != 1 || sp.parts[0].raw != "- 用 * 混排" {
		t.Fatalf("列表项切块: %+v", sp.parts)
	}
}

func TestMdPreserveEditedMarkers(t *testing.T) {
	for _, tc := range []struct{ before, edited, want string }{
		{"打开 <http://localhost:8080>。", "访问 <http://localhost:8080>。", "访问 <http://localhost:8080>。"},
		{"见 **[手册](guide.md)**。", "详见 [**指南**](guide.md)。", "详见 **[指南](guide.md)**。"},
		{"[手册](guide.md \"说明\")", "[指南](guide.md)", "[指南](guide.md \"说明\")"},
		{"<https://example.org>", "[主页](https://example.org)", "[主页](https://example.org)"},
		{"**[手册](old.md)**", "[**手册**](new.md)", "[**手册**](new.md)"},
		{"* __旧版__\n", "- **新版**", "* __新版__\n"},
		{"+ [X] _已核对_", "- [x] *已确认*", "+ [X] _已确认_"},
		{"+ [X] 已核对", "- [ ] 已核对", "+ [ ] 已核对"},
		{"7) 甲\n8) 乙", "1. 甲\n2. 丙", "7) 甲\n8) 丙"},
		{"# 标题\n* 甲\n* 乙\n\n末段", "# 标题\n\n- 丙\n- 丁\n\n末段", "# 标题\n* 丙\n* 丁\n\n末段"},
		{"__粗体和 _斜体___", "**加粗和 *斜体***", "__加粗和 _斜体___"},
		{"~旧~ 和 `*示例*`", "~~新~~ 和 `*示例*`", "~新~ 和 `*示例*`"},
		{"* __旧__", "- 新", "* 新"},
		{"* 旧", "1. 新", "1. 新"},
		{"* 甲\n* 乙", "- 甲\n\n乙", "* 甲\n\n乙"},
		{"# 标题\n正文", "标题\n\n正文", "标题\n\n正文"},
		{"_word_", "pre*word*", "pre*word*"},
	} {
		serialized := mdEditedSource(richtext.ParseMarkdown(tc.edited))
		if got := mdPreserveBody(tc.before, mdSplitBodyBlocks(tc.before), serialized); got != tc.want {
			t.Errorf("从 %q 编辑到 %q，写回 %q，期望 %q", tc.before, tc.edited, got, tc.want)
		}
	}
}
