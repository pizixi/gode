package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/lsp"
)

const goDemoSrc = "package main\n\nimport \"fmt\"\n\n// Greet 打招呼。\nfunc Greet(name string) string { return \"hi \" + name }\n\nfunc main() {\n\tfmt.Println(Greet(\"x\"))\n\tvar n int = \"bad\"\n\t_ = n\n}\n"

func lspProject(t *testing.T) (*App, *testTB, string) {
	t.Helper()
	dir := t.TempDir()
	dir, _ = filepath.EvalSymlinks(dir)
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module demo\n\ngo 1.21\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "main.go"), []byte(goDemoSrc), 0o644)
	a, tt := newTestApp(t)
	a.SetProject(dir)
	a.runDemo = false
	a.ide.bottomOpen = false
	t.Cleanup(a.CloseTerminals)
	a.ide.openFile("main.go", true)
	return a, &testTB{tt: tt}, dir
}

type testTB struct{ tt interface{ Frame() } }

func (b *testTB) frames(n int) {
	for i := 0; i < n; i++ {
		b.tt.Frame()
	}
}

func TestLanguageQueueRetirement(test *testing.T) {
	var session lspSess
	done := make(chan struct{})
	if !session.do(func() { close(done) }) {
		test.Fatal("活动队列应接收任务")
	}
	session.stopQueue()
	session.stopQueue()
	if session.do(func() {}) {
		test.Fatal("关闭后不应接收新任务")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		test.Fatal("未执行关闭前已接收的任务")
	}
	select {
	case _, open := <-session.q:
		if open {
			test.Fatal("队列关闭后仍有任务")
		}
	default:
		test.Fatal("旧队列没有关闭")
	}
}

func TestLanguageSyncDeadline(test *testing.T) {
	app, _, session, output := workspaceTestSession(test)
	tab := &ideTab{path: "main.go", buf: editor.NewBuffer("package main")}
	uri := func() string { return lsp.PathToURI(app.absPath(tab.path)) }
	now := time.Now()
	if session.syncBuffer(tab, uri, now) != 0 {
		test.Fatal("首次打开应立即同步")
	}
	tab.buf.Set("package first")
	if session.syncBuffer(tab, uri, now) != 250*time.Millisecond || session.syncBuffer(tab, uri, now.Add(200*time.Millisecond)) != 50*time.Millisecond {
		test.Fatal("重复构建只应等候剩余时间")
	}
	if session.syncBuffer(tab, uri, now.Add(250*time.Millisecond)) != 0 {
		test.Fatal("到期后应同步")
	}
	tab.buf.Set("package second")
	if session.syncBuffer(tab, uri, now.Add(time.Second)) == 0 || !session.syncBufferNow(tab, uri()) || !session.barrier() {
		test.Fatal("补全和保存应可提前同步")
	}
	if strings.Count(output.String(), "textDocument/didChange") != 2 || !strings.Contains(output.String(), "package second") {
		test.Fatal("没有按期发送两次修改")
	}
}

// 真实 gopls 走完整条链:启动 → didOpen → 诊断进问题面板与波浪线 → 转到定义 / 引用 / 补全 / 悬停。
func TestLSPRealGopls(t *testing.T) {
	if _, ok := lsp.ForFile("a.go").Find(); !ok {
		t.Skip("没有安装 gopls")
	}
	a, b, _ := lspProject(t)
	pump := func(until func() bool, what string) {
		t.Helper()
		deadline := time.Now().Add(60 * time.Second)
		for time.Now().Before(deadline) {
			b.frames(1)
			a.drainUI()
			if until() {
				return
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Fatalf("等不到:%s", what)
	}
	pump(func() bool { s := a.lspFor("main.go"); return s != nil && s.state == lspReady }, "gopls 就绪")
	pump(func() bool { ne, _ := a.lspCounts(); return ne > 0 }, "类型错误诊断")
	if ds := a.lspH.diags["main.go"]; len(ds) == 0 || ds[0].Range.Start.Line != 9 {
		t.Fatalf("诊断应在第 10 行:%+v", ds)
	}
	tb := a.ide.cur()
	b.frames(2)
	if n := len(tb.st.Diagnostics()); n == 0 {
		t.Fatal("诊断应铺成编辑器里的波浪线")
	}

	// 转到定义:调用处 Greet → 声明(第 6 行)
	off := strings.Index(goDemoSrc, "Greet(\"x\")") + 2
	a.goDefAt(tb, off)
	a.drainUI()
	if p := tb.st.CursorPos(); a.ide.cur().path != "main.go" || p.Line != 5 {
		// 定义是异步回到界面线程的:再泵一轮
		pump(func() bool { return a.ide.cur().st != nil && a.ide.cur().st.CursorPos().Line == 5 }, "跳到定义所在行")
	}

	// 引用:Greet 声明 + 调用 = 2 处
	decl := strings.Index(goDemoSrc, "func Greet") + 6
	tb.st.Select(decl, decl)
	a.showRefs("Greet")
	a.drainUI()
	pump(func() bool { return a.ide.refs != nil && len(a.ide.refs.items) >= 2 }, "引用列表")
	if a.ide.bottomTab != "refs" {
		t.Fatalf("应切到「引用」分段:%s", a.ide.bottomTab)
	}

	// 补全:fmt. 之后
	src := goDemoSrc
	at := strings.Index(src, "fmt.Println") + len("fmt.")
	tb.st.Select(at, at)
	a.completeAt(tb, editor.CompletionRequest{Offset: at, Prefix: "", Version: tb.buf.Version(), Explicit: true})
	pump(func() bool {
		if session := a.completion; session != nil {
			for _, item := range session.items {
				if item.Label == "Println" {
					return true
				}
			}
		}
		return false
	}, "fmt 的成员补全")
	// 悬停:不报错即可(内容在弹层里),这里只验证请求链路不崩
	w := strings.Index(goDemoSrc, "Greet(\"x\")") + 1
	a.hoverAt(tb, editor.HoverRequest{Offset: w, Version: tb.buf.Version()})
	a.drainUI()
	const missingImport = "package main\n\nfunc main() {\n\tfmt.Prin\n}\n"
	tb.buf.Set(missingImport)
	at = strings.Index(missingImport, ".Prin") + len(".Prin")
	tb.st.Select(at, at)
	a.completeAt(tb, editor.CompletionRequest{Offset: at, Prefix: "Prin", Version: tb.buf.Version(), Explicit: true})
	pump(func() bool {
		if session := a.completion; session != nil {
			for index, item := range session.items {
				if item.Label == "Println" {
					a.acceptCompletion(session, index)
					break
				}
			}
		}
		text := tb.buf.String()
		return strings.Contains(text, `"fmt"`) && strings.Contains(text, "fmt.Println")
	}, "未保存文档的补全与自动导入")
	if !tb.buf.Undo() || tb.buf.String() != missingImport {
		t.Fatal("gopls 的补全和导入应一并撤销")
	}
}

func TestLSPMissingServerShowsInstall(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // 找不到任何服务器
	t.Setenv("HOME", t.TempDir())
	a, b, _ := lspProject(t)
	b.frames(3)
	a.drainUI()
	s := a.lspFor("main.go")
	if s == nil || s.state != lspMissing {
		t.Fatalf("没装应是 missing:%+v", s)
	}
	a.ide.bottomOpen, a.ide.bottomTab = true, "problems"
	b.frames(2)
	tt := b.tt.(interface{ HasText(string) bool })
	if runtime.GOOS == "windows" {
		if !tt.HasText("未安装 gopls") || !tt.HasText(lspWindowsInstallHint) || tt.HasText("下载安装") {
			t.Fatal("Windows 应提示手动安装语言服务")
		}
	} else if !tt.HasText("未安装 gopls") || !tt.HasText("下载安装") {
		t.Fatal("问题面板应给出「下载安装」入口")
	}
	if tt.HasText("在终端安装") {
		t.Fatal("不再提供「在终端安装」")
	}
	if s.spec.Installable() != (runtime.GOOS != "windows") {
		t.Fatal("自动安装能力与当前平台不符")
	}
	// 重新检测:丢掉会话,下一次取用重建
	a.lspRetry(s)
	if a.lspH.sess[s.root+"|go"] != nil {
		t.Fatal("重新检测应丢掉旧会话")
	}
}

func TestRenameDocumentVersions(t *testing.T) {
	a, _, s, out := workspaceTestSession(t)
	fs := a.ide.fs
	for _, path := range []string{"helper.go", "main.go"} {
		if err := fs.Write(path, "package main\n"); err != nil {
			t.Fatal(err)
		}
		a.ide.openFile(path, true)
		if !s.syncBufferNow(a.ide.cur(), lsp.PathToURI(fs.Abs(path))) {
			t.Fatal("初次同步失败", path)
		}
	}
	helper := a.ide.tab("helper.go")
	helper.buf.Set("package main\nvar draft = 1\n")
	opened := a.renameDocuments(s)
	if !s.barrier() || !strings.Contains(out.String(), "var draft = 1") {
		t.Fatal("重命名前必须同步已切走的草稿")
	}
	uri := lsp.PathToURI(fs.Abs(helper.path))
	version := 1
	edit := lsp.TextEdit{Range: lsp.Range{Start: lsp.Position{Line: 1, Character: 4}, End: lsp.Position{Line: 1, Character: 9}}, NewText: "next"}
	changes := map[string]lsp.RenameEdits{uri: {Version: &version, Edits: []lsp.TextEdit{edit}}}
	if _, err := prepareRename(fs, a.lspPaths(), opened, changes); err == nil {
		t.Fatal("应拒绝旧版本的位置")
	}
	version = 2
	plan, err := prepareRename(fs, a.lspPaths(), opened, changes)
	if err != nil || len(plan) != 1 || plan[0].buffer != helper.buf {
		t.Fatalf("应基于已同步的草稿重命名：%v", err)
	}
	if runtime.GOOS == "windows" {
		alias := lsp.PathToURI(fs.Abs("HELPER.go"))
		changes[alias] = changes[uri]
		if _, err := prepareRename(fs, a.lspPaths(), opened, changes); err == nil {
			t.Fatal("不能对同一文件的不同大小写路径重复应用修改")
		}
		delete(changes, uri)
		plan, err = prepareRename(fs, a.lspPaths(), opened, changes)
		if err != nil || len(plan) != 1 || plan[0].path != helper.path || plan[0].buffer != helper.buf {
			t.Fatalf("应沿用原有标签路径与缓冲区：%v", err)
		}
	}
	s.closeDocument(helper.path)
	changes = map[string]lsp.RenameEdits{uri: {Edits: []lsp.TextEdit{edit}}}
	if _, err := prepareRename(fs, a.lspPaths(), a.renameDocuments(s), changes); err == nil {
		t.Fatal("不能对未同步的草稿应用基于磁盘的修改")
	}
}

// 重命名(含文档注释共 3 处)与格式化走服务器,结果落到缓冲区且可撤销。
func TestLSPRenameAndFormat(t *testing.T) {
	if _, ok := lsp.ForFile("a.go").Find(); !ok {
		t.Skip("没有安装 gopls")
	}
	a, b, _ := lspProject(t)
	pump := func(until func() bool, what string) {
		t.Helper()
		deadline := time.Now().Add(60 * time.Second)
		for time.Now().Before(deadline) {
			b.frames(1)
			a.drainUI()
			if until() {
				return
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Fatalf("等不到:%s", what)
	}
	pump(func() bool {
		s := a.lspFor("main.go")
		return s != nil && s.state == lspReady && s.docs["main.go"] != nil
	}, "gopls 就绪并已同步文档")
	tb := a.ide.cur()
	decl := strings.Index(goDemoSrc, "func Greet") + 6
	tb.st.Select(decl, decl)
	a.applyRename("Greet", "Hello")
	pump(func() bool { return strings.Count(tb.buf.String(), "Hello") == 3 }, "三处都改成 Hello")
	if strings.Contains(tb.buf.String(), "Greet") {
		t.Fatalf("不应残留旧名:%s", tb.buf.String())
	}
	if !tb.buf.Undo() || !strings.Contains(tb.buf.String(), "Greet") {
		t.Fatal("重命名应可一次撤销")
	}

	// 格式化:把缩进弄乱
	tb.buf.Set("package main\n\nfunc  main( ) {\nx:=1\n_=x\n}\n")
	pump(func() bool {
		d := a.lspH.sess[a.lspFor("main.go").root+"|go"].docs["main.go"]
		return d != nil && d.bufVer == tb.buf.Version()
	}, "改动已同步")
	a.formatDoc()
	pump(func() bool { return strings.Contains(tb.buf.String(), "func main() {") }, "格式化完成")
	if !strings.Contains(tb.buf.String(), "\tx := 1") {
		t.Fatalf("格式化结果:%q", tb.buf.String())
	}
}
