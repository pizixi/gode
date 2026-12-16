package app

import (
	"strings"
	"testing"
)

func TestSearchPanel(t *testing.T) {
	a, tt := newTestApp(t)
	a.OpenSearch()
	tt.Frame()
	if a.NavID() != "search" {
		t.Fatalf("⌘⇧F 应打开搜索:nav=%s", a.NavID())
	}
	a.SetSearch("match_path", "", false)
	tt.Frame()
	if a.sr.res.Total == 0 || len(a.sr.rows) == 0 {
		t.Fatalf("应搜到结果:%+v", a.sr.res.Total)
	}
	total := a.sr.res.Total
	// 折叠第一个文件
	a.sr.folded[a.sr.res.Files[0].Path] = true
	a.sr.rows = a.sr.flatten()
	if len(a.sr.rows) != len(a.sr.res.Files)+total-len(a.sr.res.Files[0].Matches) {
		t.Fatalf("折叠后行数不对:%d", len(a.sr.rows))
	}
	a.sr.folded = map[string]bool{}
	a.sr.rows = a.sr.flatten()
	// 点击匹配:在预览标签里打开
	var first = a.sr.res.Files[0].Matches[0]
	a.ide.openAt(first.Path, first.Line, first.Col, first.End, false)
	tt.Frame()
	if a.ide.active != first.Path {
		t.Fatalf("应打开 %s,实际 %s", first.Path, a.ide.active)
	}
	if tab := a.ide.cur(); tab.reveal != nil {
		t.Fatal("渲染后应已应用选区")
	} else if sel := tab.st.SelectedText(); !strings.EqualFold(sel, "match_path") {
		t.Fatalf("应选中命中文本,实际 %q", sel)
	}
}

func TestSearchDraftAndOpenedScope(t *testing.T) {
	a, _ := demoIDE(t)
	tab := a.ide.cur()
	tab.buf.Set("草稿中的词")
	a.splitEditor(1)
	a.SetSearch("草稿中的词", "", false)
	if a.sr.res.Total != 1 {
		t.Fatalf("分栏草稿应只命中一次，实际 %d", a.sr.res.Total)
	}
	a.sr.openedOnly = true
	a.SetSearch("normalize", "", false)
	for _, f := range a.sr.res.Files {
		if f.Path == tab.path || a.ide.tab(f.Path) == nil {
			t.Fatalf("出现旧磁盘内容或未打开的文件 %s", f.Path)
		}
	}
	a.sr.inc = "tests/**"
	a.SetSearch("草稿中的词", "", false)
	if a.sr.res.Total != 0 {
		t.Fatal("范围过滤失效")
	}
}

func TestSearchScopeCacheAndRecovery(test *testing.T) {
	app, _ := newTestApp(test)
	app.sr.inc = "src/router.rs"
	app.SetSearch("match_path", "find_route", true)
	if files := app.sr.res.Files; len(files) != 1 || files[0].Path != "src/router.rs" {
		test.Fatal("应只命中包含范围内的文件")
	}
	app.sr.inc = "{src,tests"
	app.runSearch(true)
	if !strings.Contains(app.sr.err, "要包含的文件") || app.sr.res.Total != 0 || len(app.sr.rows) != 0 {
		test.Fatal("无效范围应清空结果并指出出错的输入框")
	}
	app.sr.inc, app.sr.exc = "{src,tests}/**", "src"
	app.runSearch(true)
	if app.sr.err != "" || len(app.sr.res.Files) == 0 {
		test.Fatal("修正范围后应重新枚举匹配文件")
	}
	for _, file := range app.sr.res.Files {
		if !strings.HasPrefix(file.Path, "tests/") {
			test.Fatalf("排除目录未生效：%s", file.Path)
		}
	}
	app.sr.exc = "tests"
	app.runSearch(true)
	if len(app.sr.res.Files) == 0 || app.sr.res.Files[0].Path != "src/router.rs" {
		test.Fatal("仅改排除条件也应使候选缓存失效")
	}
}

func TestSearchReplaceAll(t *testing.T) {
	a, tt := newTestApp(t)
	a.OpenSearch()
	a.sr.inc = "src/router.rs, tests/router_test.rs"
	a.SetSearch("match_path", "find_route", true)
	tt.Frame()
	if a.sr.res.Total != 4 || !a.ide.tab("tests/router_test.rs").dirty() {
		t.Fatal("需要演示项目的 4 处命中，其中 3 处在未保存的测试文件")
	}
	var ignored searchMatch
	before := make(map[string]string)
	for _, file := range a.sr.res.Files {
		text, err := a.ide.fs.Read(file.Path)
		if err != nil {
			t.Fatal(err)
		}
		before[file.Path] = text
		if file.Path == "src/router.rs" {
			ignored = file.Matches[0]
		}
	}
	a.sr.toggleIgnored(ignored)
	a.replaceAll()
	if a.pd.title != "替换已列出的 3 处？" || !strings.Contains(a.pd.body, "涉及 1 个文件。已忽略 1 处") {
		t.Fatalf("预览范围不正确：%s，%s", a.pd.title, a.pd.body)
	}
	tt.Frame()
	if err := tt.Click("执行替换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for path, original := range before {
		if text, err := a.ide.fs.Read(path); err != nil || text != original {
			t.Fatalf("不应写入 %s：%v", path, err)
		}
	}
	const report = "已替换 0 处 · 已忽略 1 处 · 跳过 1 个文件（3 处）\ntests/router_test.rs：有未保存的修改"
	if a.sr.replaceReport != report || a.sr.res.Total != 4 || !a.sr.isIgnored(ignored) || !a.ide.tab("tests/router_test.rs").dirty() {
		t.Fatalf("应保留 4 处结果、忽略标记和草稿；实际结果 %d，报告：%s", a.sr.res.Total, a.sr.replaceReport)
	}
}

// 多根工作区:搜索可限定到某个文件夹;限定后结果只来自那个文件夹,空结果写明范围;退出工作区清除范围。
func TestSearchFolderScope(t *testing.T) {
	a, tt := newTestApp(t)
	a.ActivateWorkspace("ws-fullstack")
	a.OpenSearch()
	a.SetSearch("render", "", false)
	tt.Frame()
	if a.sr.res.Total == 0 {
		t.Fatal("全部文件夹应搜到 render")
	}
	a.setSearchScope("web-dashboard")
	tt.Frame()
	if a.sr.res.Total == 0 {
		t.Fatal("限定 web-dashboard 应仍有结果")
	}
	for _, f := range a.sr.res.Files {
		if !strings.HasPrefix(f.Path, "web-dashboard/") {
			t.Fatalf("结果应只来自 web-dashboard:%s", f.Path)
		}
	}
	if !strings.HasPrefix(a.searchSummary(), "在 web-dashboard 内") {
		t.Fatalf("摘要应写明范围:%q", a.searchSummary())
	}
	a.setSearchScope("router-demo")
	tt.Frame()
	if a.sr.res.Total != 0 || a.searchSummary() != "router-demo 内没有结果" {
		t.Fatalf("router-demo 内没有 render:%d %q", a.sr.res.Total, a.searchSummary())
	}
	if a.scopeIdx() != 0 {
		t.Fatalf("范围序号:%d", a.scopeIdx())
	}
	a.setSearchScope("")
	tt.Frame()
	if a.sr.res.Total == 0 || a.scopeIdx() != -1 {
		t.Fatal("清除范围后应恢复全部结果")
	}
	// 右键「仅在此文件夹搜索」等价于限定范围;退出工作区清除
	a.setSearchScope("docs-site")
	a.leaveWorkspace()
	if a.sr.scope != "" {
		t.Fatal("退出工作区应清除范围")
	}
}
