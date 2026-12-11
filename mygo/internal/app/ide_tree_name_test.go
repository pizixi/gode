package app

import "testing"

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
