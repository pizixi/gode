package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"gode/internal/theme"
)

func TestTreeNameMixedScriptHighlight(test *testing.T) {
	const name = "路由API_说明.md"
	start, end := treeNameMatch(name, "由api_说")
	accent := ui.Color{R: 120, A: 255}
	spans := treeNameSpans(name, start, end, accent)
	var text, hit string
	for _, span := range spans {
		text += span.Text
		if span.Underline && span.Color == accent {
			hit += span.Text
		}
		for _, letter := range span.Text {
			if letter > 127 && span.Size != theme.Px(12.5) || letter <= 127 && span.Size != 0 {
				test.Errorf("%c 的字号不符：%v", letter, span.Size)
			}
		}
	}
	if text != name || hit != "由API_说" || treeNameSpans("apiClient.ts", 0, 0, accent) != nil {
		test.Errorf("文件名或过滤片段不符：%q，%q", text, hit)
	}
}

func TestTreeCapitalNames(test *testing.T) {
	for _, sample := range []struct {
		name      string
		directory bool
		capitals  bool
	}{
		{"README.md", false, true}, {"HTTP2_API.go", false, true}, {".ENV", false, true}, {"ÉTÉ.md", false, true},
		{"README.md", true, false}, {"API/HTTP2", true, true}, {"apiClient.ts", false, false},
		{"路由API_说明.md", false, false}, {"archive-2026.12.json", false, false}, {"123", false, false}, {"A.go", false, false},
	} {
		if treeCapitalName(sample.name, sample.directory) != sample.capitals {
			test.Errorf("名称排版分类不符：%s", sample.name)
		}
	}
}

func TestTreeNameMatchKeepsOriginalCharacters(test *testing.T) {
	for _, sample := range []struct{ name, folded, want string }{
		{"README.md", "read", "READ"}, {"路由API_说明.md", "api", "API"},
		{"Kİ组件.ts", "ki", "Kİ"}, {"Kİ组件.ts", "组件", "组件"}, {"编译🌱.go", "🌱.g", "🌱.g"},
		{"README.md", "", ""}, {"read.rs", "readme", ""},
	} {
		start, end := treeNameMatch(sample.name, sample.folded)
		if got := sample.name[start:end]; got != sample.want {
			test.Errorf("%s 中的 %s 应高亮 %q，而非 %q", sample.name, sample.folded, sample.want, got)
		}
	}
}
