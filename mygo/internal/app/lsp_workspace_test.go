package app

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/lsp"
	"gode/internal/workspace"
)

func workspaceTestSession(test *testing.T) (*App, string, *lspSess, *bytes.Buffer) {
	test.Helper()
	app := New(Options{})
	app.proj = test.TempDir()
	app.ide.useFS(workspace.NewOS(app.proj), nil, nil)
	input, writer := io.Pipe()
	output := &bytes.Buffer{}
	client := lsp.NewClient(input, output, lsp.Handlers{})
	session := &lspSess{root: app.proj, spec: lsp.ForFile("main.go"), state: lspReady, c: client, docs: make(map[string]*lspDoc)}
	key := app.proj + "|" + session.spec.ID
	app.lspH.sess = map[string]*lspSess{key: session}
	test.Cleanup(func() {
		writer.Close()
		<-client.Done()
		session.stopQueue()
	})
	return app, key, session, output
}

func TestWorkspaceCancelPreparationLeavesEditorAlone(test *testing.T) {
	app, _, _, output := workspaceTestSession(test)
	ctx, cancel := context.WithCancel(test.Context())
	defer cancel()
	app.lspH.wsPreparing = cancel
	app.cancelWorkspaceDiag()
	if ctx.Err() == nil || app.anyWsScanning() || output.Len() != 0 {
		test.Fatal("准备期间没有诊断请求，取消扫描不应向语言服务发送任何取消消息")
	}
}

func TestLanguageDocumentLifetime(t *testing.T) {
	a, _, s, out := workspaceTestSession(t)
	const name = "main.go"
	if err := a.ide.fs.Write(name, "package main"); err != nil {
		t.Fatal(err)
	}
	a.ide.openFile(name, true)
	tab := a.ide.cur()
	if a.lspFor(name) != s || len(a.lspH.roots) != 1 {
		t.Fatal("语言服务目录未缓存")
	}
	s.syncBufferNow(tab, lsp.PathToURI(a.absPath(name)))
	a.splitEditor(1)
	a.ide.closeEditorTab(tab)
	if !s.tracks(name) {
		t.Fatal("另一个分栏仍在使用文档")
	}
	a.ide.closeEditorTab(a.ide.cur())
	if !s.barrier() || s.tracks(name) || strings.Count(out.String(), "textDocument/didClose") != 1 {
		t.Fatal("最后一个标签应关闭语言服务文档", out.String())
	}
	a.ide.filesCache = []string{name}
	a.lspWorkspaceScan()
	a.drainUI()
	if !s.tracks(name) || a.releaseScanDocuments() <= 0 {
		t.Fatal("未等待迟到诊断")
	}
	a.lspH.releaseAt = a.now()
	a.releaseScanDocuments()
	if !s.barrier() || s.tracks(name) {
		t.Fatal("未释放临时检查文档")
	}
}

func TestOutlineUnicodeColumn(t *testing.T) {
	buf := editor.NewBuffer("中文😀 symbol {\n}\n")
	items := lspDocSymbols([]lsp.DocSymbol{{Name: "symbol", Range: lsp.Range{Start: lsp.Position{Character: 5}}, BodyEnd: 1}}, buf.Snapshot())
	if len(items) != 1 || items[0].Col != len("中文😀 ") || items[0].End != 1 {
		t.Fatal(items)
	}
}

func TestWorkspaceResumeLateDiagnostics(test *testing.T) {
	app, key, session, output := workspaceTestSession(test)
	if err := os.Mkdir(filepath.Join(app.proj, "src"), 0o755); err != nil {
		test.Fatal(err)
	}
	const file = "src/main.go"
	if err := os.WriteFile(app.ide.fs.Abs(file), []byte("package demo"), 0o600); err != nil {
		test.Fatal(err)
	}
	app.ide.tabs = []*ideTab{{id: "diff:" + file, path: file, diff: true}}
	app.ide.tabs2 = []*ideTab{
		{id: "draft.go", path: "draft.go", buf: editor.NewBuffer("package unsaved")},
		{id: "diff:draft.go", path: "draft.go", diff: true},
	}
	app.ide.filesCache = []string{file, "draft.go"}
	session.state = lspStarting
	app.lspWorkspaceScan()
	if !app.anyWsScanning() || output.Len() > 0 {
		test.Fatal("服务启动前应等待，不应直接发送文档")
	}
	session.state = lspReady
	app.resumeWorkspaceScan(key, session)
	app.drainUI()
	if app.anyWsScanning() || !strings.Contains(output.String(), "package unsaved") || !strings.Contains(output.String(), "package demo") {
		test.Fatal("就绪后应同时发送未保存的分栏内容与磁盘文件")
	}
	if len(app.ide.textCache) != 0 {
		test.Error("工作区诊断不应读写界面线程的正文缓存")
	}
	message := lsp.PublishDiagnostics{URI: lsp.PathToURI(app.ide.fs.Abs(file)), Diagnostics: []lsp.Diagnostic{{Severity: 1, Message: "示例"}}}
	app.lspDiags(session, message)
	if len(app.lspH.wsDiags[file]) != 1 {
		test.Fatal("文件发送完毕后才推送的诊断也应出现在本轮结果中")
	}
	app.lspWorkspaceScan()
	app.drainUI()
	current, previous := 2, 1
	message.Version = &current
	app.lspDiags(session, message)
	app.lspDiags(session, lsp.PublishDiagnostics{URI: message.URI, Version: &previous})
	if len(app.lspH.wsDiags[file]) != 1 || len(app.lspH.diags[file]) != 1 {
		test.Fatal("上一版本迟到的空诊断不能清除新一轮的结果")
	}
	app.lspDiags(session, lsp.PublishDiagnostics{URI: message.URI})
	if len(app.lspH.wsDiags) != 0 {
		test.Fatal("空诊断应清除对应文件的旧结果")
	}
	app.ide.filesCache = []string{}
	app.lspWorkspaceScan()
	app.lspDiags(session, message)
	if len(app.lspH.wsDiags) != 0 {
		test.Fatal("前一轮的文件不能污染新的检查范围")
	}
}

func TestWorkspaceRescanDropsQueuedProgress(test *testing.T) {
	app, key, _, _ := workspaceTestSession(test)
	const file = "main.go"
	app.ide.tabs = []*ideTab{{id: file, path: file, buf: editor.NewBuffer("package main")}}
	app.ide.filesCache = []string{file}
	app.lspH.diags = map[string][]lsp.Diagnostic{file: {{Severity: 1, Message: "上一轮"}}}
	app.lspWorkspaceScan()
	if app.lspH.wsScan[key] == nil {
		test.Fatal("首次扫描应产生待回传的进度")
	}
	app.ide.filesCache = []string{}
	app.lspWorkspaceScan()
	app.drainUI()
	if app.lspH.wsScan[key] != nil || len(app.lspH.wsDiags) != 0 {
		test.Fatal("重新检查后不应回填上一轮进度或结果")
	}
}

func TestWorkspaceLimitCompatibility(test *testing.T) {
	app := New(Options{})
	for _, sample := range []struct {
		stored any
		want   int
	}{
		{" 150 ", 150}, {1, 1}, {float64(projectFileLimit), projectFileLimit},
		{"0", defaultWorkspaceDiagLimit}, {12.5, defaultWorkspaceDiagLimit},
		{"5001", defaultWorkspaceDiagLimit}, {"abc", defaultWorkspaceDiagLimit},
	} {
		app.prefs.Update(map[string]any{pWorkspaceDiagLimit: sample.stored})
		if got := app.workspaceDiagLimit(); got != sample.want {
			test.Fatalf("设置 %v：期望 %d，得到 %d", sample.stored, sample.want, got)
		}
	}
	clean, ignored := importableSettings(map[string]any{pWorkspaceDiagLimit: "250"})
	app.applySettingsBackup("备份.mcsettings", clean)
	if ignored != 0 || app.workspaceDiagLimit() != 250 {
		test.Fatal("应接受旧版数字字符串备份")
	}
	if _, ignored := importableSettings(map[string]any{pWorkspaceDiagLimit: "-1"}); ignored != 1 {
		test.Fatal("应跳过无效的备份值")
	}
	app.set.scanLimitText, app.set.scanLimitDirty = "5001", true
	app.applyScanLimitInput()
	if app.workspaceDiagLimit() != 250 || !app.set.scanLimitDirty {
		test.Fatal("越界输入不能覆盖已应用的上限")
	}
	app.set.scanLimitText = "800"
	app.applyScanLimitInput()
	if app.prefs.Int(pWorkspaceDiagLimit, 0) != 800 || app.set.scanLimitDirty {
		test.Fatal("应将合法的扫描上限保存为整数")
	}
	app.resetPref(setRow{key: pWorkspaceDiagLimit})
	if app.prefs.Has(pWorkspaceDiagLimit) || app.workspaceDiagLimit() != defaultWorkspaceDiagLimit {
		test.Fatal("恢复默认应清除覆盖")
	}
}

func TestWorkspaceCandidatesDoNotStartServers(test *testing.T) {
	app := New(Options{})
	app.SetProject(test.TempDir())
	app.ide.filesCache = []string{"z.go", "not-a-source.unknown", "a.go"}
	if got := workspaceCandidates(test.Context(), app.ide.filesCache, false, nil); !slices.Equal(got, []string{"a.go", "z.go"}) || !slices.Equal(app.ide.filesCache, []string{"z.go", "not-a-source.unknown", "a.go"}) {
		test.Fatalf("筛选候选时不应启动语言服务器：%v", got)
	}
	spec := lsp.ForFile("a.go")
	key := app.proj + "|" + spec.ID
	session := &lspSess{root: app.proj, spec: spec, state: lspStarting}
	app.lspH.sess = map[string]*lspSess{key: session}
	app.setWorkspaceDiagLimit(1)
	app.lspWorkspaceScan()
	if state := app.lspH.wsScan[key]; state == nil || !state.Scanning || !slices.Equal(state.pending, []string{"a.go"}) {
		test.Fatal("只应为限额内的候选等待语言服务就绪")
	}
	app.setWorkspaceDiagLimit(2)
	if app.wsScanTruncatedAt() != 1 {
		test.Fatal("调整偏好不应改写前一次扫描的上限提示")
	}
	app.lspWorkspaceScan()
	if app.wsScanTruncatedAt() != 0 || len(app.lspH.wsScan[key].pending) != 2 {
		test.Fatal("恰好等于上限不应误报截断")
	}
	app.cancelWorkspaceDiag()
	if app.anyWsScanning() || app.lspH.wsScan[key].pending != nil {
		test.Fatal("取消后不应保留等待启动的任务")
	}
}

func TestLspWorkspaceScanBumpsGen(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.SetProject(t.TempDir())
	a.prefs.Set("lsp.workspaceDiag", true)
	gen := a.lspH.workspaceGen
	a.lspWorkspaceScan()
	if a.lspH.workspaceGen != gen+1 {
		t.Fatalf("启动扫描应递增 workspaceGen: %d -> %d", gen, a.lspH.workspaceGen)
	}
}
