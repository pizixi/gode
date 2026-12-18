package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

func TestBuiltinFormat(t *testing.T) {
	indent := editor.Indentation{Style: editor.IndentSpaces, Width: 2}
	// Go:gofmt
	out, by, err := builtinFormat("a.go", "package a\nfunc  f( ){\nx:=1\n_=x}\n", indent)
	if err != nil || by != "Go" || !strings.Contains(out, "func f() {") {
		t.Fatalf("Go 格式化不对:%q %q %v", out, by, err)
	}
	if _, _, err := builtinFormat("a.go", "package a\nfunc (", indent); err == nil {
		t.Fatal("语法错误的 Go 应报错")
	}
	// JSON:按缩进宽度整理,非法的报错且原样返回
	out, _, err = builtinFormat("a.json", `{"a":[1,2],"b":{"c":1}}`, indent)
	if err != nil || !strings.Contains(out, "{\n  \"a\": [") || !strings.HasSuffix(out, "}\n") {
		t.Fatalf("JSON 格式化不对:%q %v", out, err)
	}
	indent.Width = 4
	out, _, _ = builtinFormat("a.json", `{"a":1}`, indent)
	if !strings.Contains(out, "\n    \"a\"") {
		t.Fatalf("4 空格缩进不对:%q", out)
	}
	if o, _, err := builtinFormat("a.json", `{"a":`, indent); err == nil || o != `{"a":` {
		t.Fatal("非法 JSON 应报错并原样返回")
	}
	// 文本:去行尾空白,末尾恰好一个换行,保留 CRLF
	if got := formatText("a  \nb\t\n\n\n"); got != "a\nb\n" {
		t.Fatalf("文本整理不对:%q", got)
	}
	if got := formatText("a \r\nb\r\n\r\n"); got != "a\r\nb\r\n" {
		t.Fatalf("CRLF 应保留:%q", got)
	}
	if formatText("") != "" {
		t.Fatal("空文件保持为空")
	}
	// Markdown:围栏里不动,硬换行保留,空行压缩
	src := "\n\n# 标题  \n\n\n\n正文  \n下一行 \n\n```\n  代码   \n\n\n\n```\n"
	want := "# 标题\n\n正文  \n下一行\n\n```\n  代码   \n\n\n\n```\n"
	if got := formatMarkdown(src); got != want {
		t.Fatalf("Markdown 整理不对:\n%q\n想要\n%q", got, want)
	}
	// 幂等
	if got := formatMarkdown(want); got != want {
		t.Fatalf("格式化应当幂等:%q", got)
	}
}

func TestMarkdownHelpers(t *testing.T) {
	f, b := mdSplitFront("---\ndescription: x\n---\n\n# 标题\n")
	if f != "---\ndescription: x\n---\n" || b != "\n# 标题\n" {
		t.Fatalf("YAML 头拆分不对:%q | %q", f, b)
	}
	if f, b := mdSplitFront("# 没有头\n"); f != "" || b != "# 没有头\n" {
		t.Fatal("没有 YAML 头时原样返回")
	}
	if f, _ := mdSplitFront("---\n没有结束\n"); f != "" {
		t.Fatal("没有结束线不算 YAML 头")
	}
	for src, whole := range map[string]bool{
		"| a | b |\n| --- | --- |\n| 1 | 2 |\n": false,
		"- 项\n  | a |\n  | - |\n":               true,
		"正文\n\n<details>\n</details>\n":         true,
		"见[^1]\n\n[^1]: 脚注\n":                   true,
		"```\n| a |\n| - |\n<div>\n```\n":       false,
		"---\n\n正文 <https://x.dev>\n":           false,
		"# 普通\n\n- 列表\n":                        false,
		"[跳转](#小节)\n\n## 小节\n":                  false,
	} {
		state := prepareMdState("手册.md", src, 1)
		if state.failed || (state.reader != nil) != whole || state.doc == nil && state.segsText() != src {
			t.Errorf("预览应保留原文，整篇解析应为 %t，内容 %q", whole, src)
		}
	}
}

func TestMarkdownWysiwyg(t *testing.T) {
	a, tt := demoIDE(t)
	d := a.ide
	d.openFile("docs/routing.md", true)
	tt.Frame()
	tb := d.cur()
	if tb == nil || a.mdSource(tb) || !tb.md.canEdit(tb) || tb.md.doc == nil || tb.dirty() {
		t.Fatal("Markdown 应默认打开可编辑预览")
	}
	version := tb.buf.Version()
	a.toggleMdView()
	tt.Frame()
	if !a.mdSource(tb) {
		t.Fatal("应切换至源码")
	}
	a.toggleMdView()
	tt.Frame()
	if a.mdSource(tb) || !tb.md.canEdit(tb) || tb.md.doc == nil || tb.buf.Version() != version {
		t.Fatal("切到预览应建立可编辑文档，不改写源码")
	}
	// 文档里改了 → 序列化回缓冲区,文件变脏
	md := tb.md
	md.doc.SetText(richtext.ParseMarkdown("# 改过\n\n新内容\n"))
	a.mdWrite(tb, md)
	if tb.buf.String() != "# 改过\n\n新内容\n" || !tb.dirty() || !md.edited {
		t.Fatalf("写回缓冲区不对:%q", tb.buf.String())
	}
	tt.Frame() // 缓冲区版本与文档一致:不应重新读入
	if md.ver != tb.buf.Version() {
		t.Fatal("写回后版本应对齐")
	}
	// 源码里改了 → 下一帧文档重新读入
	tb.buf.Set("# 源码里改的\n")
	tt.Frame()
	if got := md.doc.Text().Markdown(); got != "# 源码里改的" {
		t.Fatalf("缓冲区变化后文档应重新读入:%q", got)
	}
	a.prefs.Set(pMdView, 0)
	a.setMdMode(tb, true)
	if !a.mdSource(tb) {
		t.Fatal("手动切到源码")
	}
	a.toggleMdView()
	if a.mdSource(tb) {
		t.Fatal("切换后应回到所见即所得")
	}
	tb.mdMode = 0
	if a.mdSource(tb) {
		t.Fatal("明确选择预览时应按偏好打开")
	}
	a.prefs.Set(pMdView, 1)
	if !a.mdSource(tb) {
		t.Fatal("偏好为源码时默认源码")
	}
	a.prefs.Reset(pMdView)
	if a.mdSource(tb) {
		t.Fatal("重置偏好应回到预览")
	}

	// 含顶层表格:按段预览(正文 + 可编辑网格),不建整篇文档,打开也不改写文件
	d.openFile("docs/api.md", true)
	tt.Frame()
	api := d.cur()
	if !api.md.canEdit(api) || api.md.doc != nil || !mdSegsHaveTable(api.md.segs) {
		t.Fatalf("含表格应分段预览:%+v", api.md)
	}
	if api.dirty() {
		t.Fatal("只浏览不能弄脏文件")
	}

	// 可投影的 HTML:按段预览,HTML 保持渲染态,普通正文和表格仍可编辑
	d.openFile("docs/embed.md", true)
	tt.Frame()
	emb := d.cur()
	if !emb.md.canEdit(emb) || emb.md.doc != nil || !mdSegsHaveTable(emb.md.segs) {
		t.Fatalf("可投影 HTML 应进入混排所见即所得:%+v", emb.md)
	}
	if emb.dirty() {
		t.Fatal("打开混排预览不应弄脏文件")
	}

	// 带 YAML 头的规则文件:头原样保留
	d.openFile(".cursor/rules/style.mdc", true)
	tt.Frame()
	rule := d.cur()
	if rule.md == nil || rule.md.doc == nil || !strings.HasPrefix(rule.md.front, "---\ndescription: 代码风格") {
		t.Fatalf("YAML 头应单独保留:%+v", rule.md)
	}
	before := rule.buf.String()
	rule.md.doc.SetText(richtext.ParseMarkdown("# 风格\n\n- 只改了这里\n"))
	a.mdWrite(rule, rule.md)
	got := rule.buf.String()
	if !strings.HasPrefix(got, rule.md.front) || !strings.HasSuffix(got, "- 只改了这里\n") || got == before {
		t.Fatalf("写回应保留 YAML 头:%q", got)
	}
}

func TestFormatBuiltinOnTab(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/routing.md", true)
	tt.Frame()
	tb := a.ide.cur()
	tb.buf.Set("# 标题   \n\n\n\n正文\n")
	a.formatDoc() // 没有语言服务器 → 内置
	if tb.buf.String() != "# 标题\n\n正文\n" || !strings.Contains(a.toast, "已格式化") {
		t.Fatalf("内置格式化没生效:%q toast=%q", tb.buf.String(), a.toast)
	}
	a.formatDoc()
	if a.toast != "已经是格式化好的" {
		t.Fatalf("已整齐应提示:%q", a.toast)
	}
	// 保存时去行尾空白
	a.prefs.Set(pTrimSave, true)
	a.ide.openFile("README.md", true)
	tt.Frame()
	rd := a.ide.cur()
	a.setMdMode(rd, true) // 源码模式才整理
	rd.buf.Set("# r   \n\n\n正文  \n")
	if err := a.ide.save(); err != nil {
		t.Skip("演示文件系统不可写:", err)
	}
	if rd.buf.String() != "# r\n\n\n正文\n" {
		t.Fatalf("保存时应去掉行尾空白:%q", rd.buf.String())
	}
	a.prefs.Reset(pTrimSave)
}

func TestWrapToggleAndShortcut(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("src/router.rs", true)
	tt.Frame()
	if a.prefs.Bool(pEdWrap, false) {
		t.Fatal("默认不换行")
	}
	tt.ClickAt(640, 320) // 聚焦编辑器
	tt.Frame()
	tt.Key(ui.Alt, ui.KeyZ)
	tt.Frame()
	if !a.prefs.Bool(pEdWrap, false) || !a.ide.cur().st.SoftWrap {
		t.Fatal("⌥Z 应开启自动换行并作用到编辑器")
	}
	a.toggleWrap()
	if a.prefs.Bool(pEdWrap, false) {
		t.Fatal("再切一次应关闭")
	}
}

func TestTabMenusActions(t *testing.T) {
	a, tt := demoIDE(t)
	d := a.ide
	d.tabs, d.active = nil, ""
	for _, p := range []string{"README.md", "docs/guide.md", "src/router.rs", "tests/case_test.rs"} {
		d.openFile(p, true)
	}
	tt.Frame()
	d.tab("docs/guide.md").buf.Set("# 改了\n") // 未保存
	// 关闭已保存:只留下脏标签
	n := a.closeTabsWhere(func(tb *ideTab) bool { return tb.dirty() })
	if n != 3 || len(d.tabs) != 1 || d.tabs[0].path != "docs/guide.md" {
		t.Fatalf("关闭已保存应只留脏标签:n=%d tabs=%d", n, len(d.tabs))
	}
	// 已关闭的记在栈里,⇧⌘T 逆序重开
	if len(d.closed) != 3 {
		t.Fatalf("应记下 3 个已关闭标签:%v", d.closed)
	}
	last := d.closed[len(d.closed)-1]
	a.reopenClosed()
	if d.tab(last) == nil || len(d.closed) != 2 {
		t.Fatalf("应重新打开 %s:closed=%v", last, d.closed)
	}
	// 关闭右侧 / 其他
	d.openFile("README.md", true)
	ix := a.tabIndex("docs/guide.md")
	a.closeTabsWhere(func(x *ideTab) bool { return a.tabIndex(x.id) <= ix })
	if a.tabIndex("docs/guide.md") != len(d.tabs)-1 {
		t.Fatal("关闭右侧后当前标签应是最后一个")
	}
	a.closeTabsWhere(func(x *ideTab) bool { return x.id == "docs/guide.md" })
	if len(d.tabs) != 1 {
		t.Fatalf("关闭其他后只剩一个:%d", len(d.tabs))
	}
	// 在文件树中定位:展开各级目录并选中
	a.nav, d.sel = "scm", ""
	a.revealInTree("src/handlers/users.rs")
	if a.nav != "files" || !d.open["src"] || !d.open["src/handlers"] || d.sel != "src/handlers/users.rs" {
		t.Fatalf("定位文件树不对:nav=%s open=%v sel=%s", a.nav, d.open, d.sel)
	}
}
