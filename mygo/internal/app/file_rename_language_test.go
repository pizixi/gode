package app

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func renameForSyntaxTest(test *testing.T, app *App, from, name string) {
	test.Helper()
	app.beginRenameFile(from)
	app.fo.buf = name
	app.commitFileOp()
	if app.fo.active() {
		test.Fatalf("无法将 %s 改名为 %s：%s", from, name, app.fo.err)
	}
}

func TestRenameNewFileHighlightsBothPanesBeforeSave(test *testing.T) {
	app := newFilterApp()
	app.beginNew("", false)
	app.fo.buf = "1"
	app.commitFileOp()
	primary := app.ide.cur()
	if primary == nil || primary.path != "1" || primary.buf.Language() != nil {
		test.Fatal("新建无后缀文件应作为纯文本打开")
	}
	const code = "package main\n\nfunc main() {}\n"
	primary.st.Insert(code)
	app.splitEditor(1)
	secondary := app.ide.curOn(1)
	if secondary == nil || secondary == primary || secondary.buf != primary.buf {
		test.Fatal("拆分后的两个标签应共享原缓冲区")
	}
	buffer, primaryState, secondaryState := primary.buf, primary.st, secondary.st
	primaryState.Select(0, len("package"))
	secondaryState.GoTo(editor.Pos{Line: 2, Col: 4})
	primarySelection, secondarySelection := primaryState.Selection(), secondaryState.Selection()
	version := buffer.Version()
	renameForSyntaxTest(test, app, "1", "main.go")
	if app.ide.curOn(0) != primary || app.ide.curOn(1) != secondary || primary.path != "main.go" || secondary.path != "main.go" ||
		primary.buf != buffer || secondary.buf != buffer || primary.st != primaryState || secondary.st != secondaryState {
		test.Fatal("改名不能重新创建任一标签、视图或缓冲区")
	}
	if primaryState.Selection() != primarySelection || secondaryState.Selection() != secondarySelection ||
		!primary.dirty() || !secondary.dirty() || buffer.Version() != version || buffer.String() != code {
		test.Fatal("改名应保留各分栏的光标、选区和未保存的内容")
	}
	language := buffer.Language()
	if unwrapBracketLang(language) != editor.LanguageFor("main.go") || language == nil || language.Tokenizer == nil {
		test.Fatal("第一次保存之前，原缓冲区就应使用 Go 分词器")
	}
	tokens, _ := language.Tokenizer.Tokenize(buffer.Line(0), 0, nil)
	if len(tokens) == 0 || tokens[0].Kind != editor.TokenKeyword || tokens[0].End != len("package") {
		test.Fatalf("改名后 package 应已是关键字标记：%v", tokens)
	}
	if !buffer.Undo() || buffer.Len() != 0 || !buffer.Redo() || buffer.String() != code {
		test.Fatal("改名前的输入仍应可撤销和重做")
	}
	if err := app.ide.saveTab(secondary); err != nil {
		test.Fatal(err)
	}
	if disk, err := app.ide.fs.Read("main.go"); err != nil || disk != code || primary.dirty() || secondary.dirty() || buffer.Language() != language {
		test.Fatal("保存应写入新路径、同步两侧并保持已选定的高亮语言")
	}
}

func TestRenameRespectsManualLanguageAndFollowFilename(test *testing.T) {
	app := newFilterApp()
	app.ide.openFile("src/router.rs", true)
	primary := app.ide.cur()
	primary.langPick = "file.py"
	app.applyLangPick(primary)
	app.splitEditor(1)
	secondary := app.ide.curOn(1)
	renameForSyntaxTest(test, app, "src", "lib")
	renameForSyntaxTest(test, app, "lib/router.rs", "router.go")
	if secondary == nil || secondary.langPick != primary.langPick || primary.path != "lib/router.go" || secondary.path != primary.path ||
		unwrapBracketLang(primary.buf.Language()) != editor.LanguageFor("file.py") {
		test.Fatal("分栏、父目录改名及文件后缀变化都应保留手动选定的 Python")
	}
	secondary.langPick = "file.txt"
	app.applyLangPick(secondary)
	if primary.langPick != "file.txt" || primary.buf.Language() != nil {
		test.Fatal("从另一个分栏手选纯文本应立即生效")
	}
	secondary.langPick = ""
	app.applyLangPick(secondary)
	if primary.langPick != "" || unwrapBracketLang(primary.buf.Language()) != editor.LanguageFor("router.go") {
		test.Fatal("恢复跟随文件名应识别改名后的 Go 后缀")
	}
	renameForSyntaxTest(test, app, "lib/router.go", "router.unknown-suffix")
	if primary.buf.Language() != nil || secondary.buf.Language() != nil {
		test.Fatal("未知后缀应即时退回纯文本，而非保留旧的 Go 分词器")
	}
}

func TestFirstSaveDetectsCSVFromCurrentBuffer(test *testing.T) {
	app := newFilterApp()
	tab := app.newUntitled(0)
	buffer := tab.buf
	const target, content = "src/report.csv", "姓名;年龄\n小林;27\n"
	tab.st.Insert(content)
	if err := app.ide.fs.Write(target, content); err != nil {
		test.Fatal(err)
	}
	app.finishUntitledSave(tab, target, content, tab.targetEOL(), buffer.Version(), diskSnap{})
	if app.ide.cur() != tab || tab.buf != buffer || tab.buf.Language() != csvLang(';') || tab.dirty() {
		test.Fatal("首次保存应在原缓冲区使用与重新打开相同的 CSV 彩虹列和分隔符")
	}
}
