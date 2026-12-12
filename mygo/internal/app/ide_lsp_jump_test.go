package app

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/lsp"
	"gode/internal/workspace"
)

func TestDefinitionReusesNestedEditor(test *testing.T) {
	const filename = "mygo/目录 A/main.go"
	const prefix = "/*注释🌱*/ func "
	const source = "package main\n" + prefix + "Run() {}\nfunc main() { Run() }\n"
	app := New(Options{Demo: true})
	app.proj = test.TempDir()
	fs := &countedTextFS{Mem: workspace.NewMem("项目", map[string]string{filename: "package main\n"})}
	model := app.ide
	model.useFS(fs, nil, nil)
	model.openFile(filename, true)
	tab := model.cur()
	buffer := tab.buf
	buffer.Set(source)
	tab.st.GoTo(editor.Pos{Line: 2, Col: 15})
	tab.pinned = true
	absolute := filepath.Join(app.proj, filename)
	start := lsp.ColToUTF16(prefix, len(prefix))
	span := lsp.Range{Start: lsp.Position{Line: 1, Character: start}, End: lsp.Position{Line: 1, Character: start + 3}}
	location := lsp.Location{URI: lsp.PathToURI(absolute), Range: span}
	relative, local := app.locRel(location)
	if !local || relative != filename || app.lspRelFromURI(location.URI) != filename {
		test.Fatalf("定义和诊断应使用文件树的路径：%q", relative)
	}
	app.jumpToLSP(relative, span)
	if !model.canBack() || model.nav[0].line != 2 || model.nav[model.ni].id != filename {
		test.Fatal("历史应保留调用点，目标使用原标签标识")
	}
	for _, target := range []string{absolute, filepath.FromSlash(filename), "./" + filename} {
		app.jumpToLSP(target, span)
		if model.cur() != tab || len(model.tabs) != 1 || model.sel != filename || !tab.pinned || tab.buf != buffer || !tab.dirty() || fs.reads != 1 {
			test.Fatalf("跳转到 %q 不应重开文件或替换未保存的缓冲区", target)
		}
		if tab.reveal == nil || *tab.reveal != [3]int{1, len(prefix), len(prefix) + 3} {
			test.Fatalf("应按未保存文本的 UTF-16 列精确选中 Run：%v", tab.reveal)
		}
	}
	if runtime.GOOS == "windows" {
		app.jumpToLSP(strings.ToUpper(absolute), span)
		if model.cur() != tab || len(model.tabs) != 1 {
			test.Fatal("Windows 路径大小写差异不应新增标签")
		}
	}
}

func TestDefinitionKeepsFocusedSplitAndWorkspaceRoot(test *testing.T) {
	app := New(Options{Demo: true})
	first, second := test.TempDir(), test.TempDir()
	app.proj = first
	model := app.ide
	multi := workspace.NewMulti("工作区", []workspace.Root{{Name: "服务", FS: workspace.NewOS(first)}, {Name: "客户端", FS: workspace.NewOS(second)}})
	model.useFS(workspace.NewWithExternal(multi), nil, nil)
	for _, name := range []string{"服务/src/main.go", "客户端/src/main.go"} {
		tab := &ideTab{id: name, path: name}
		model.decodeTab(tab, "package main\nfunc Run() {}", nil)
		model.addTab(tab)
	}
	app.splitEditor(1)
	active := model.cur()
	span := lsp.Range{Start: lsp.Position{Line: 1, Character: 5}, End: lsp.Position{Line: 1, Character: 8}}
	app.jumpToLSP(filepath.Join(second, "src", "main.go"), span)
	if model.cur() != active || active.reveal == nil || model.curOn(0).reveal != nil || len(model.tabs2) != 1 {
		test.Fatal("两栏共享同一文件时只定位当前分栏")
	}
	app.jumpToLSP(filepath.Join(first, "src", "main.go"), span)
	if model.paneSel != 0 || model.cur().path != "服务/src/main.go" || len(model.tabs) != 2 || len(model.tabs2) != 1 {
		test.Fatal("跨根跳转应复用目标所在分栏，不串到同名文件")
	}
}

func TestDefinitionWaitsForTextLoad(test *testing.T) {
	const filename = "src/tool.go"
	app := New(Options{Demo: true})
	fs := &countedTextFS{Mem: workspace.NewMem("项目", map[string]string{filename: "中文 Test\n"})}
	app.ide.useFS(fs, nil, nil)
	tab := &ideTab{id: filename, path: filename}
	app.ide.addTab(tab)
	work := app.prepareTextOpen(tab)
	app.jumpToLSP(filepath.FromSlash(filename), lsp.Range{Start: lsp.Position{Character: 3}, End: lsp.Position{Character: 7}})
	if fs.reads != 0 || tab.pendingJump == nil || tab.reveal != nil {
		test.Fatal("读取期间应排队定位，不在前台重复读取")
	}
	work()()
	if fs.reads != 1 || tab.pendingJump != nil || tab.reveal == nil || *tab.reveal != [3]int{0, 7, 11} {
		test.Fatal("文本就绪后应按实际字节列选中 Test")
	}
}

func TestRestoreDuplicateDefinitionTabs(test *testing.T) {
	app := New(Options{Demo: true})
	legacy := "./" + filepath.FromSlash("src/main.go")
	group := savedEditor{Tabs: []savedTab{{Path: "src/main.go", Pinned: true}, {Path: legacy}, {Path: "other/main.go"}}, Active: legacy}
	tabs, active := app.restoreEditor(group, &untitledBudget{}, map[string]bool{})
	if len(tabs) != 2 || !tabs[0].pinned || active != "src/main.go" {
		test.Fatalf("还原时应在单个分栏内合并别名，保留其他目录的同名文件：%d %q", len(tabs), active)
	}
}

func TestReferencesReuseEditorAndReadEachFileOnce(test *testing.T) {
	const here = "src/main.go"
	const other = "src/util.go"
	root := test.TempDir()
	fs := &countedTextFS{Mem: workspace.NewMem("项目", map[string]string{here: "旧内容", other: "Run()\nRun()\n"})}
	opened := map[string]editor.Snapshot{here: editor.NewBuffer("中文 Run()").Snapshot()}
	currentURI, otherURI := lsp.PathToURI(filepath.Join(root, here)), lsp.PathToURI(filepath.Join(root, other))
	locations := []lsp.Location{
		{URI: otherURI},
		{URI: currentURI, Range: lsp.Range{Start: lsp.Position{Character: 3}}},
		{URI: otherURI, Range: lsp.Range{Start: lsp.Position{Line: 1}}},
		{URI: "untitled:buffer"},
	}
	items := (lspPaths{project: root}).references(fs, opened, locations)
	if len(items) != 3 || fs.reads != 1 {
		test.Fatalf("应保留三处有效引用，只读一次未打开的文件：%d 处，%d 次读取", len(items), fs.reads)
	}
	for _, item := range items {
		if item.path == here && item.text == "中文 Run()" && item.col == len("中文 ") {
			return
		}
	}
	test.Fatal("引用应按未保存的当前内容计算文本和列号")
}
