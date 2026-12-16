package search

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"gode/internal/workspace"
)

func fixture() *workspace.Mem {
	return workspace.NewMem("p", map[string]string{
		"src/router.rs":     "pub fn match_path(&self) {}\n// 忽略 match_path 的大小写\nlet MATCH_PATH = 1;\n",
		"src/lib.rs":        "mod router;\n",
		"tests/router_t.rs": "r.match_path(\"/Users\");\nr.matchXpath();\n",
		"target/debug/x.rs": "match_path in target\n",
		"node_modules/a.js": "match_path\n",
		"assets/bin.dat":    "ab\x00match_path",
		"notes/中文.md":       "你好 match_path 世界\n",
	})
}

func TestRunBasics(t *testing.T) {
	res, err := Run(context.Background(), fixture(), Query{Text: "match_path"})
	if err != nil {
		t.Fatal(err)
	}
	// router.rs 3 处(含大写,默认不区分大小写)、router_t.rs 1 处、中文.md 1 处;target / node_modules / 二进制被跳过
	if res.Total != 5 || len(res.Files) != 3 {
		t.Fatalf("应 5 处 / 3 个文件,实际 %d / %d:%+v", res.Total, len(res.Files), res.Files)
	}
	// 中文行的列按字符计
	for _, f := range res.Files {
		if f.Path == "notes/中文.md" && (f.Matches[0].Col != 3 || f.Matches[0].End != 13) {
			t.Fatalf("字符列不对:%+v", f.Matches[0])
		}
	}
	// 区分大小写 + 全词
	res, _ = Run(context.Background(), fixture(), Query{Text: "match_path", Case: true, Word: true})
	if res.Total != 4 {
		t.Fatalf("区分大小写应 4 处,实际 %d", res.Total)
	}
	// 正则
	res, _ = Run(context.Background(), fixture(), Query{Text: `match.path`, Regex: true})
	if res.Total != 6 { // 多了 matchXpath
		t.Fatalf("正则应 6 处,实际 %d", res.Total)
	}
	// 非法正则报错
	if _, err := Run(context.Background(), fixture(), Query{Text: "(", Regex: true}); err == nil {
		t.Fatal("非法正则应报错")
	}
}

func TestRunDenseUnicodeLineLimit(t *testing.T) {
	line := strings.Repeat("甲猫", MaxMatches+1)
	fs := workspace.NewMem("p", map[string]string{"dense.txt": line + "\r\n猫"})
	queries := map[string]Query{
		"字面量":      {Text: "猫"},
		"必含字符的正则":  {Text: `[猫虎]`, Regex: true},
		"可匹配空串的正则": {Text: `猫|x*`, Regex: true},
	}
	for name, q := range queries {
		t.Run(name, func(t *testing.T) {
			res, err := Run(context.Background(), fs, q)
			if err != nil || res.Total != MaxMatches || !res.Truncated || len(res.Files) != 1 {
				t.Fatalf("预期截断到 %d 处，实际 %d 处、截断 %t、错误 %v", MaxMatches, res.Total, res.Truncated, err)
			}
			matches := res.Files[0].Matches
			if first := matches[0]; first.Line != 0 || first.Col != 1 || first.End != 2 || first.Text != line {
				t.Fatalf("首个命中的行列或文本不对，行 %d，列 %d-%d", first.Line, first.Col, first.End)
			}
			if last := matches[len(matches)-1]; last.Line != 0 || last.Col != MaxMatches*2-1 || last.End != MaxMatches*2 {
				t.Fatalf("末尾命中应在首行停在上限，行 %d，列 %d-%d", last.Line, last.Col, last.End)
			}
		})
	}
}

func TestReplacementMatchesRowPreview(t *testing.T) {
	fs := workspace.NewMem("项目", map[string]string{"a": "getUser GETNAME"})
	query := Query{Text: "get([a-z]+)", Regex: true, PreserveCase: true}
	res, err := Run(t.Context(), fs, query)
	if err != nil || res.Total != 2 {
		t.Fatal(res, err)
	}
	r, err := NewReplacer(query, "fetch$1")
	if err != nil {
		t.Fatal(err)
	}
	f := res.Files[0]
	preview := r.PreviewText(f.Matches[0]) + " " + r.PreviewText(f.Matches[1])
	text, n, err := r.WriteFile(fs, f)
	if err != nil || n != 2 || preview != text || text != "fetchUser FETCHNAME" {
		t.Fatal(preview, text, n, err)
	}
}

func TestPreviewOfSearchMatchSkipsLongIndent(t *testing.T) {
	line := strings.Repeat(" \t", 10000) + "甲猫乙猫"
	fs := workspace.NewMem("项目", map[string]string{"indent.txt": line})
	res, err := Run(context.Background(), fs, Query{Text: "猫"})
	if err != nil || res.Total != 2 || len(res.Files) != 1 {
		t.Fatalf("预期两处命中，实际 %d 处，错误 %v", res.Total, err)
	}
	pre, hit, post := Preview(res.Files[0].Matches[1], 30)
	if pre != "甲猫乙" || hit != "猫" || post != "" {
		t.Fatalf("第二处命中的预览为 %q、%q、%q", pre, hit, post)
	}
}

func TestGlobFilters(t *testing.T) {
	q := Query{Text: "match_path", Include: "*.rs"}
	if res, _ := Run(context.Background(), fixture(), q); len(res.Files) != 2 {
		t.Fatalf("只含 .rs 应 2 个文件:%d", len(res.Files))
	}
	q = Query{Text: "match_path", Include: "src/**,tests/**", Exclude: "*_t.rs"}
	if res, _ := Run(context.Background(), fixture(), q); len(res.Files) != 1 || res.Files[0].Path != "src/router.rs" {
		t.Fatalf("包含 + 排除不对:%+v", res.Files)
	}
	q = Query{Text: "match_path", Include: "{src,notes}/**"} // 花括号里的逗号不拆
	if res, _ := Run(context.Background(), fixture(), q); len(res.Files) != 2 {
		t.Fatalf("花括号 glob 应 2 个文件:%d", len(res.Files))
	}
	// 不使用忽略规则:target 与 node_modules 也搜
	if res, _ := Run(context.Background(), fixture(), Query{Text: "match_path", NoIgnore: true}); len(res.Files) != 5 {
		t.Fatalf("关闭忽略应搜到 5 个文件:%d", len(res.Files))
	}
}

func TestInvalidScopeStopsBeforeEnumerating(test *testing.T) {
	for _, query := range []Query{
		{Text: "match_path", Include: "{src,tests"},
		{Text: "match_path", Include: "*.go,src}/**"},
		{Text: "match_path", Exclude: "src/**, {tests"},
		{Text: "match_path", Include: ", ,"},
		{Text: "match_path", Include: "{src,}**"},
		{Text: "match_path", Exclude: "{src, ,tests}/**"},
		{Text: "match_path", Include: "{}**"},
		{Text: "(", Regex: true},
	} {
		result, err := RunWithCatalog(test.Context(), fixture(), query, func(workspace.EntryFilter) ([]string, bool) {
			test.Fatal("查询无效时不应读取候选清单")
			return nil, false
		})
		if err == nil || result.Total != 0 {
			test.Fatalf("无效查询不应扩大到全项目：%+v", query)
		}
		if _, err := NewReplacer(query, "find_route"); err == nil {
			test.Fatalf("无效查询不应允许替换：%+v", query)
		}
	}
}

func TestSearchScopePrecedesPathBudget(test *testing.T) {
	keep, err := compileScope(Query{Exclude: "builds/**"})
	if err != nil || keep(workspace.Entry{Path: "builds", Dir: true}) {
		test.Fatal("排除整个子树时不应进入目录")
	}
	files := workspace.NewMem("项目", map[string]string{"builds/a.go": "hit", "builds/b.go": "hit", "src/lib/main.go": "hit"})
	for _, query := range []Query{{Text: "hit", Include: "src/**/*.go"}, {Text: "hit", Exclude: "builds"}} {
		result, err := RunWithCatalog(test.Context(), files, query, func(keep workspace.EntryFilter) ([]string, bool) {
			return workspace.FilteredSearchFiles(test.Context(), files, 1, false, keep)
		})
		if err != nil || result.Truncated || len(result.Files) != 1 || result.Files[0].Path != "src/lib/main.go" {
			test.Fatalf("范围外文件不应占用候选名额：%+v，错误 %v", result, err)
		}
	}
}

func TestDirectoryScopeConsistency(test *testing.T) {
	ctx := test.Context()
	files := workspace.NewMem("项目", map[string]string{
		"main.go":              "命中",
		"other/src/file.go":    "命中",
		"src/lib/deep/file.go": "命中",
		"src/lib/inner.go":     "命中",
		"src/main.go":          "命中",
		"src2/file.go":         "命中",
	})
	paths, _ := workspace.SearchFiles(ctx, files, 10, false)
	for pattern, matched := range map[string][]string{
		"src/":                {"src/main.go", "src/lib/inner.go", "src/lib/deep/file.go"},
		"src/**":              {"src/main.go", "src/lib/inner.go", "src/lib/deep/file.go"},
		"src/**/":             {"src/lib/inner.go", "src/lib/deep/file.go"},
		"src/**/**":           {"src/main.go", "src/lib/inner.go", "src/lib/deep/file.go"},
		"**/src/":             {"other/src/file.go", "src/main.go", "src/lib/inner.go", "src/lib/deep/file.go"},
		"src/{lib,main.go}/":  {"src/lib/inner.go", "src/lib/deep/file.go"},
		"src/**/{deep,file}/": {"src/lib/deep/file.go"},
	} {
		for _, exclude := range []bool{false, true} {
			query := Query{Text: "命中", Include: pattern}
			if exclude {
				query.Include, query.Exclude = "", pattern
			}
			var want []string
			for _, path := range paths {
				if slices.Contains(matched, path) != exclude {
					want = append(want, path)
				}
			}
			check := func(result Result, err error) {
				test.Helper()
				var got []string
				for _, file := range result.Files {
					got = append(got, file.Path)
				}
				if err != nil || result.Truncated || !slices.Equal(got, want) {
					test.Fatalf("模式 %q，排除 %t：预期 %v，实际 %v，截断 %t，错误 %v", pattern, exclude, want, got, result.Truncated, err)
				}
			}
			check(Run(ctx, files, query))
			check(RunWithCatalog(ctx, files, query, func(keep workspace.EntryFilter) ([]string, bool) {
				return workspace.FilteredSearchFiles(ctx, files, len(want), false, keep)
			}))
			query.Paths = paths
			check(Run(ctx, files, query))
		}
	}
}

func TestDirectoryScopeReplacement(test *testing.T) {
	files := workspace.NewMem("项目", map[string]string{"src/main.go": "原文", "src/lib/file.go": "原文", "other/src/lib/file.go": "原文"})
	query := Query{Text: "原文", Include: "src/", Exclude: "src/**/"}
	result, err := Run(test.Context(), files, query)
	if err != nil || len(result.Files) != 1 || result.Files[0].Path != "src/main.go" {
		test.Fatalf("应仅命中根下 src 的直属文件：%+v，错误 %v", result, err)
	}
	if count, err := Replace(files, query, "替换", result.Files[0].Matches); err != nil || count != 1 {
		test.Fatalf("应只替换一处，实际 %d，错误 %v", count, err)
	}
	for _, path := range []string{"src/lib/file.go", "other/src/lib/file.go"} {
		if text, err := files.Read(path); err != nil || text != "原文" {
			test.Fatalf("范围外文件 %s 不应改变：%q，错误 %v", path, text, err)
		}
	}
}

func TestGlobstarMatchesWholeDirectories(t *testing.T) {
	files := map[string]string{
		"src/router.go":              "hit",
		"src/nested/router.go":       "hit",
		"src/other-router.go":        "hit",
		"src/nested/other-router.go": "hit",
		"outside/router.go":          "hit",
	}
	fs := workspace.NewMem("p", files)
	const pattern = "src/**/router.go"
	matched := map[string]bool{"src/router.go": true, "src/nested/router.go": true}
	for _, q := range []Query{{Text: "hit", Include: pattern}, {Text: "hit", Exclude: pattern}} {
		want := len(matched)
		including := q.Include != ""
		if !including {
			want = len(files) - want
		}
		res, err := Run(context.Background(), fs, q)
		if err != nil || len(res.Files) != want {
			t.Fatalf("预期 %d 个文件，实际 %+v，错误 %v", want, res.Files, err)
		}
		for _, f := range res.Files {
			if matched[f.Path] != including {
				t.Fatalf("%+v 不应留下 %s", q, f.Path)
			}
		}
	}
}

func TestSearchIncludesIgnoredDiskDirectories(t *testing.T) {
	root := workspace.NewOS(t.TempDir())
	for _, path := range []string{"src/main.go", "target/out.txt", "node_modules/pkg/main.js", ".git/config"} {
		if err := root.Create(path, false); err != nil {
			t.Fatal(err)
		}
		if err := root.Write(path, "命中"); err != nil {
			t.Fatal(err)
		}
	}
	fs := workspace.NewWithExternal(workspace.NewMulti("工作区", []workspace.Root{{Name: "项目", FS: root}}))
	ctx := context.Background()
	for _, include := range []bool{false, true} {
		want := []string{"项目/src/main.go"}
		if include {
			want = append(want, "项目/target/out.txt", "项目/node_modules/pkg/main.js")
		}
		slices.Sort(want)
		paths, capped := workspace.SearchFiles(ctx, fs, 10, include)
		slices.Sort(paths)
		if capped || !slices.Equal(paths, want) {
			t.Fatalf("包含忽略项 %t 时应枚举 %v，实际 %v，截断 %t", include, want, paths, capped)
		}
		res, err := Run(ctx, fs, Query{Text: "命中", NoIgnore: include})
		found := make([]string, 0, len(res.Files))
		for _, f := range res.Files {
			found = append(found, f.Path)
		}
		slices.Sort(found)
		if err != nil || !slices.Equal(found, want) {
			t.Fatalf("包含忽略项 %t 时应命中 %v，实际 %v，错误 %v", include, want, found, err)
		}
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Run(ctx, fixture(), Query{Text: "x"}); err == nil {
		t.Fatal("已取消应返回错误")
	}
	_ = time.Second
}

func TestReplace(t *testing.T) {
	fs := fixture()
	q := Query{Text: "match_path"}
	res, _ := Run(context.Background(), fs, q)
	// 只替换 router.rs 的第 0 行与第 1 行,忽略第 2 行(大写那处)
	var picks []Match
	for _, f := range res.Files {
		if f.Path == "src/router.rs" {
			picks = f.Matches[:2]
		}
	}
	n, err := Replace(fs, q, "find_route", picks)
	if err != nil || n != 2 {
		t.Fatalf("应替换 2 处:%d %v", n, err)
	}
	got, _ := fs.Read("src/router.rs")
	want := "pub fn find_route(&self) {}\n// 忽略 find_route 的大小写\nlet MATCH_PATH = 1;\n"
	if got != want {
		t.Fatalf("替换结果不对:\n%q\n%q", got, want)
	}
	// 其它文件不动
	if o, _ := fs.Read("tests/router_t.rs"); o != "r.match_path(\"/Users\");\nr.matchXpath();\n" {
		t.Fatal("没被选中的文件不应改动")
	}
}

func TestReplaceRegexAndCase(t *testing.T) {
	fs := workspace.NewMem("p", map[string]string{"a.txt": "foo(1) foo(2)\nFoo FOO foo\n"})
	q := Query{Text: `foo\((\d)\)`, Regex: true}
	res, _ := Run(context.Background(), fs, q)
	n, _ := Replace(fs, q, "bar[$1]", res.Files[0].Matches)
	if got, _ := fs.Read("a.txt"); n != 2 || got != "bar[1] bar[2]\nFoo FOO foo\n" {
		t.Fatalf("捕获组替换不对 n=%d %q", n, got)
	}
	q = Query{Text: "foo", PreserveCase: true}
	res, _ = Run(context.Background(), fs, q)
	var picks []Match
	for _, m := range res.Files[0].Matches {
		picks = append(picks, m)
	}
	Replace(fs, q, "bar", picks)
	if got, _ := fs.Read("a.txt"); got != "bar[1] bar[2]\nBar BAR bar\n" {
		t.Fatalf("保留大小写不对:%q", got)
	}
}

func TestSearchAndReplacePreserveBOMAndLineEndings(t *testing.T) {
	const path = "mixed.txt"
	fs := workspace.NewMem("p", map[string]string{path: "\ufeff甲猫\r\n甲猫\r甲猫\n甲猫"})
	q := Query{Text: `^甲(猫)$`, Regex: true}
	res, err := Run(context.Background(), fs, q)
	if err != nil || res.Total != 4 || len(res.Files) != 1 {
		t.Fatalf("预期在四行各命中一次，实际 %d 处、%d 个文件，错误 %v", res.Total, len(res.Files), err)
	}
	f := res.Files[0]
	for i, m := range f.Matches {
		if m.Line != i || m.Col != 0 || m.End != 2 || m.Text != "甲猫" {
			t.Fatalf("行列或文本不对：%+v", m)
		}
	}
	f.Matches = f.Matches[:3]
	r, err := NewReplacer(q, "${1}咪")
	if err != nil {
		t.Fatal(err)
	}
	_, n, err := r.WriteFile(fs, f)
	if err != nil || n != 3 {
		t.Fatalf("预期替换三处，实际 %d 处，错误 %v", n, err)
	}
	got, err := fs.Read(path)
	if want := "\ufeff猫咪\r\n猫咪\r猫咪\n甲猫"; err != nil || got != want {
		t.Fatalf("预期保留 BOM、各行行尾和未选中的最后一行，实际 %q，错误 %v", got, err)
	}
}

func TestWriteFileKeepsSelectionOrder(test *testing.T) {
	fs := workspace.NewMem("项目", map[string]string{"one.txt": "猫猫\n猫"})
	query := Query{Text: "猫"}
	result, err := Run(test.Context(), fs, query)
	if err != nil || result.Total != 3 {
		test.Fatalf("未得到预期的 3 处命中：%v", err)
	}
	file := result.Files[0]
	file.Matches = []Match{file.Matches[2], file.Matches[0]}
	writer, err := NewReplacer(query, "狗")
	if err != nil {
		test.Fatal(err)
	}
	text, count, err := writer.WriteFile(fs, file)
	if err != nil || count != 2 || text != "狗猫\n狗" || file.Matches[0].Line != 1 {
		test.Fatalf("写入应按位置处理，但不改变调用方的选择顺序：%q，%d，%v", text, count, err)
	}
}

func TestPreview(t *testing.T) {
	m := Match{Text: "        pub fn match_path(&self) -> Option<&Handler> {", Col: 15, End: 25}
	pre, hit, post := Preview(m, 40)
	if pre != "pub fn " || hit != "match_path" || len([]rune(post)) > 24 {
		t.Fatalf("预览不对:%q %q %q", pre, hit, post)
	}
	long := Match{Text: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa hit bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Col: 47, End: 50}
	pre, hit, post = Preview(long, 30)
	if hit != "hit" || pre[:3] != "…" || post[len(post)-3:] != "…" {
		t.Fatalf("长行应前后截断:%q %q %q", pre, hit, post)
	}
}

func TestPreviewClipsLongUnicodeMatch(t *testing.T) {
	line := strings.Repeat("甲", 10000) + strings.Repeat("猫", 10000) + "结束"
	fs := workspace.NewMem("p", map[string]string{"long.txt": line})
	res, err := Run(context.Background(), fs, Query{Text: `猫+`, Regex: true})
	if err != nil || res.Total != 1 || len(res.Files) != 1 {
		t.Fatalf("预期一条长命中，实际 %d 处、%d 个文件，错误 %v", res.Total, len(res.Files), err)
	}
	pre, hit, post := Preview(res.Files[0].Matches[0], 60)
	if pre != "" || hit != strings.Repeat("猫", 59)+"…" || post != "" {
		t.Fatal("长命中应在字符边界截断，省略号须计入预览上限")
	}
}
