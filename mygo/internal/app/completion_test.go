package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/demo"
	"gode/internal/lsp"
)

func TestCompletionImportAcceptanceAndUndo(test *testing.T) {
	app := New(Options{Demo: true})
	app.demoCompletion("import")
	session := app.completion
	if session == nil || len(session.items) != 2 {
		test.Fatal("示例未进入候选列表")
	}
	for _, key := range []ui.Key{ui.KeyDown, ui.KeyTab} {
		if !app.completionInput(session.tab, ui.InputEvent{Kind: ui.InputKeyDown, Key: key}) {
			test.Fatal("候选列表未处理按键", key)
		}
	}
	want := "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Printf\n}\n"
	if session.buffer.String() != want || session.tab.st.Cursor() != strings.Index(want, "Printf")+len("Printf") || app.completion != nil {
		test.Fatal("应应用所选的候选及导入，并将光标留在替换末尾")
	}
	if !session.buffer.Undo() || session.buffer.String() != demo.CompletionSource || !session.buffer.Redo() || session.buffer.String() != want {
		test.Fatal("补全和导入必须是同一个撤销步骤")
	}
	if saved, err := app.ide.fs.Read(session.path); err != nil || saved != demo.CompletionSource {
		test.Fatal("接受补全不能直接改写磁盘")
	}
}

func TestCompletionUTF16AndReplaceSuffix(test *testing.T) {
	const before = "🧭中.Pri尾\n下行\n"
	buffer := editor.NewBuffer(before)
	span := func(start, end int) *lsp.Range {
		return &lsp.Range{Start: lsp.Position{Character: start}, End: lsp.Position{Character: end}}
	}
	req := editor.CompletionRequest{Offset: len("🧭中.Pri"), Prefix: "Pri", Version: buffer.Version()}
	item := lsp.CompletionItem{Label: "标签不是插入文本", TextEdit: &lsp.CompletionEdit{Insert: span(4, 7), Replace: span(4, 8), NewText: "Print"}, AdditionalTextEdits: []lsp.TextEdit{
		{Range: lsp.Range{Start: lsp.Position{Line: 1, Character: 2}, End: lsp.Position{Line: 1, Character: 2}}, NewText: "!"},
		{Range: *span(0, 0), NewText: "导入\r\n"},
	}}
	edits, caret, err := completionEdits(buffer.Snapshot(), req, item)
	if err != nil {
		test.Fatal(err)
	}
	buffer.Edit(edits...)
	if buffer.String() != "导入\n🧭中.Print\n下行!\n" || caret != len("导入\n🧭中.Print") {
		test.Fatalf("替换范围、行尾或光标计算错误：%q，光标 %d", buffer.String(), caret)
	}
}

func TestCompletionRejectsInvalidEdits(test *testing.T) {
	buffer := editor.NewBuffer("😀.Pri")
	req := editor.CompletionRequest{Offset: buffer.Len(), Prefix: "Pri", Version: buffer.Version()}
	for name, edits := range map[string][]lsp.TextEdit{
		"半个代理对": {{Range: lsp.Range{End: lsp.Position{Character: 1}}}},
		"越过行尾":  {{Range: lsp.Range{End: lsp.Position{Character: 7}}}},
		"越过末行":  {{Range: lsp.Range{End: lsp.Position{Line: 1}}}},
		"反向范围":  {{Range: lsp.Range{Start: lsp.Position{Character: 3}}}},
		"覆盖主编辑": {{Range: lsp.Range{End: lsp.Position{Character: 5}}}},
		"同点插入":  {{NewText: "甲"}, {NewText: "乙"}},
	} {
		item := lsp.CompletionItem{Label: "Print", AdditionalTextEdits: edits}
		if plan, _, err := completionEdits(buffer.Snapshot(), req, item); err == nil || plan != nil {
			test.Errorf("%s 不应产生可应用的编辑", name)
		}
	}
}

func TestStaleCompletionNeverImports(test *testing.T) {
	for _, name := range []string{"继续编辑", "切换标签", "移动光标", "只读", "取消"} {
		test.Run(name, func(test *testing.T) {
			app := New(Options{Demo: true})
			app.demoCompletion("import")
			session := app.completion
			switch name {
			case "继续编辑":
				session.buffer.Edit(editor.Edit{Start: session.buffer.Len(), End: session.buffer.Len(), Text: "\n"})
			case "切换标签":
				app.ide.openFile("src/router.rs", true)
			case "移动光标":
				session.tab.st.Select(0, 0)
			case "只读":
				session.tab.st.ReadOnly = true
			case "取消":
				app.completionInput(session.tab, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEscape})
			}
			before := session.buffer.String()
			app.acceptCompletion(session, 0)
			if session.buffer.String() != before {
				test.Fatal("过期候选修改了文本")
			}
		})
	}
}
