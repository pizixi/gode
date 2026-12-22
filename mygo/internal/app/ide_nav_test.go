package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/workspace"
)

func demoIDE(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	a, tt := quickApp(t)
	tt.Frame()
	a.ide.seedDemo()
	tt.Frame()
	return a, tt
}

func TestLocalIndexTextBudget(test *testing.T) {
	const source = "func Main() {}"
	model := &ide{fs: workspace.NewMem("项目", map[string]string{
		"main.go":  source,
		"large.go": strings.Repeat("x", localIndexFileLimit+1),
	})}
	model.textCacheBytes = localIndexTextLimit
	if symbols := model.fileSyms("main.go"); len(symbols) != 1 || symbols[0].Name != "Main" || len(model.textCache) != 0 {
		test.Fatal("缓存已满时仍应能查找符号，不再保留正文")
	}
	model.invalidate()
	if _, ok := model.fileText("large.go"); ok {
		test.Fatal("不能读取超过单文件上限的未打开文件")
	}
	for range 2 {
		if text, ok := model.fileText("main.go"); !ok || text != source || model.textCacheBytes != len(source) {
			test.Fatal("清空后应重新缓存，重复读取不能重复计费")
		}
	}
	model.tabs = []*ideTab{{id: "main.go", path: "main.go", buf: editor.NewBuffer("未保存")}}
	if text, ok := model.fileText("main.go"); !ok || text != "未保存" {
		test.Fatal("已打开文件必须优先使用缓冲区")
	}
}

func TestGoToDefinitionAndHistory(t *testing.T) {
	a, tt := demoIDE(t)
	d := a.ide
	tb := d.tab("src/router.rs")
	// 光标放在 match_path 里的 normalize(path) 调用上
	line := -1
	for i := 0; i < tb.buf.LineCount(); i++ {
		if strings.Contains(tb.buf.Line(i), "let key = normalize(path);") {
			line = i
		}
	}
	if line < 0 {
		t.Fatal("演示文件里找不到调用点")
	}
	col := strings.Index(tb.buf.Line(line), "normalize") + 2
	d.active = "src/router.rs"
	tb.st.GoTo(editor.Pos{Line: line, Col: col})
	a.goDef()
	tt.Frame()
	if p, _ := d.curPos(); p.id != "src/router.rs" || !strings.Contains(tb.buf.Line(p.line), "fn normalize") {
		t.Fatalf("转到定义没落在 fn normalize 上:%+v", p)
	}
	if !d.canBack() {
		t.Fatal("跳转后应能后退")
	}
	a.navGo(-1)
	tt.Frame()
	if p, _ := d.curPos(); p.line != line {
		t.Fatalf("后退应回到调用点(行 %d),得到 %d", line, p.line)
	}
	if !d.canForward() {
		t.Fatal("后退后应能前进")
	}
	a.navGo(1)
	tt.Frame()
	if p, _ := d.curPos(); !strings.Contains(tb.buf.Line(p.line), "fn normalize") {
		t.Fatalf("前进应回到定义,得到 %+v", p)
	}
}

func TestRefsAndRename(t *testing.T) {
	a, _ := demoIDE(t)
	d := a.ide
	refs := d.findRefs("normalize")
	files := map[string]bool{}
	for _, r := range refs {
		files[r.path] = true
	}
	if len(refs) < 3 {
		t.Fatalf("normalize 至少有定义 + 2 处调用,得到 %d 处", len(refs))
	}
	a.showRefs("normalize")
	// 演示模式下 normalize 的引用面板用的是固定的演示数据(含项目外 / 测试文件 / 超长行),条数与本地扫描不必相等
	if d.bottomTab != "refs" || d.refs == nil || len(d.refs.items) < 3 {
		t.Fatalf("引用面板没有打开 / 数量不对:%q %+v", d.bottomTab, d.refs)
	}
	readme, _ := d.fs.Read("README.md")
	original := d.cur().buf.String()
	a.requestRename("normalize", "canonical", true)
	if !a.pd.open || a.pd.ok == nil || strings.Contains(d.cur().buf.String(), "canonical") {
		t.Fatal("预览应等用户确认后再修改")
	}
	a.pd.ok()
	if got := d.cur().buf.String(); got != strings.ReplaceAll(original, "normalize", "canonical") {
		t.Fatalf("重命名应准确修改演示定义和调用，得到 %q", got)
	}
	if after, _ := d.fs.Read("README.md"); after != readme || len(d.findRefs("canonical")) != 3 {
		t.Fatal("同名说明文字也被修改或修改范围有误")
	}
	if defs := d.findDefs("canonical", ""); len(defs) == 0 {
		t.Fatal("重命名后找不到新名的定义")
	}
}

func TestRenameRejectedAndStale(t *testing.T) {
	a, _ := demoIDE(t)
	d := a.ide
	tab := d.cur()
	original := tab.buf.String()
	a.requestRename("normalize", "changed", true)
	if a.pd.ok == nil {
		t.Fatal("未显示预览")
	}
	tab.buf.Set(original + "// 继续输入")
	a.pd.ok()
	if tab.buf.String() != original+"// 继续输入" {
		t.Fatal("预览期间的编辑被覆盖")
	}
	a.closeProjDlg()
	a.runDemo = false
	a.applyRename("normalize", "changed")
	if a.pd.okText != "按文本查找" || tab.buf.String() != original+"// 继续输入" {
		t.Fatal("无语言服务时应由用户选择是否查找同名文本")
	}
}

func TestRenameGroupUndo(t *testing.T) {
	a, _ := demoIDE(t)
	var plan []renameFile
	for _, path := range []string{"src/router.rs", "tests/router_test.rs"} {
		buf := a.ide.tab(path).buf
		plan = append(plan, renameFile{path: path, buffer: buf, before: buf.Snapshot(), edits: []editor.Edit{{Text: "// 标记"}}})
	}
	if !a.applyRenamePlan(plan) || !a.ide.canUndoRename() {
		t.Fatal("跨文件修改未能成组")
	}
	tab := a.ide.tab(plan[1].path)
	tab.buf = editor.NewBuffer("另一份草稿")
	tab.buf.Edit(editor.Edit{Text: "// 独立修改"})
	if tab.buf.Version() != plan[1].buffer.Version() || a.ide.canUndoRename() {
		t.Fatal("替换缓冲区后，即使版本号相同也不能成组撤销")
	}
	tab.buf = plan[1].buffer
	a.undoRename()
	for _, f := range plan {
		if f.buffer.String() != f.before.String() {
			t.Fatal("跨文件撤销遗漏", f.path)
		}
	}
}

func TestMinimapOverlayInfo(t *testing.T) {
	a, _ := demoIDE(t)
	tb := a.ide.tab("src/router.rs")
	tb.st.GoTo(editor.Pos{Line: 17, Col: 20}) // 在 normalize 之类的单词上
	info := a.overlayInfo(tb)
	if len(info.git) == 0 {
		t.Error("router.rs 相对 HEAD 有改动,迷你地图左缘应有 Git 刻度")
	}
	if got := gitMarks("a\nb\n", "a\nB\nc\n"); got[1] != '~' || got[2] != '+' {
		t.Errorf("gitMarks 不对:%v", got)
	}
}

func TestMinimapOverlaySearchUpdatesWithoutEditing(t *testing.T) {
	a, _ := demoIDE(t)
	tab := a.ide.tab("src/router.rs")
	query, caseSensitive := "HASHMAP", false
	tab.fq, tab.fcs = &query, &caseSensitive
	if info := a.overlayInfo(tab); len(info.found) == 0 {
		t.Fatal("忽略大小写时应命中 HashMap")
	}
	caseSensitive = true
	if info := a.overlayInfo(tab); len(info.found) != 0 {
		t.Fatal("区分大小写后不应命中 HASHMAP")
	}
	query = "HashMap"
	if info := a.overlayInfo(tab); len(info.found) == 0 {
		t.Fatal("修改查找词后应重新命中 HashMap")
	}
}

func TestWordHighlightsShareAndInvalidate(test *testing.T) {
	buffer := editor.NewBuffer("name names _name name\n中文 name")
	tab := &ideTab{buf: buffer, st: &editor.State{Buffer: buffer}}
	marks := tab.currentWordHighlights()
	if !slices.Equal(marks.starts, []int{0, 17, 29}) || !slices.Equal(marks.lines, []int{0, 1}) {
		test.Fatalf("应仅高亮整词，按字节定位并按行去重：%v %v", marks.starts, marks.lines)
	}
	first := &marks.starts[0]
	tab.st.Select(18, 18)
	if current := tab.currentWordHighlights(); len(current.starts) == 0 || &current.starts[0] != first {
		test.Fatal("切换到同一单词的其他位置不应重扫")
	}
	tab.st.Select(0, 4)
	if len(tab.currentWordHighlights().starts) != 0 {
		test.Fatal("选中文字后应清除同词高亮")
	}
	tab.st.Select(0, 0)
	tab.currentWordHighlights()
	buffer.Set("中文 中文")
	tab.st.Select(0, 0)
	if current := tab.currentWordHighlights(); !slices.Equal(current.starts, []int{0, 7}) {
		test.Fatalf("编辑后应重新计算中文高亮：%v", current.starts)
	}
}

func TestWordHighlightsDoNotKeepWordBeforeCursor(test *testing.T) {
	buffer := editor.NewBuffer("name next")
	tab := &ideTab{buf: buffer, st: &editor.State{Buffer: buffer}}
	tab.st.Select(len("name"), len("name"))
	if marks := tab.currentWordHighlights(); len(marks.starts) != 0 {
		test.Fatalf("光标在单词末尾时不应继续高亮前一个单词：%v", marks.starts)
	}
	tab.st.Select(len("name "), len("name "))
	if marks := tab.currentWordHighlights(); !slices.Equal(marks.starts, []int{5}) {
		test.Fatalf("光标进入下一个单词后应恢复整词高亮：%v", marks.starts)
	}
}

func TestWordHighlightsBoundDenseLines(test *testing.T) {
	text := editor.NewBuffer(strings.Repeat("item ", 20000) + "\n" + strings.Repeat("item\n", minimapMarkLines)).Snapshot()
	marks := wordHighlights{word: "item"}
	marks.collect(text)
	if len(marks.starts) != wordHighlightLimit || len(marks.lines) != minimapMarkLines || marks.lines[minimapMarkLines-1] != minimapMarkLines-1 {
		test.Fatalf("单行密集命中不应突破正文上限，也不应截断地图：%d 处，%d 行", len(marks.starts), len(marks.lines))
	}
	longWord := strings.Repeat("标识", 2048)
	marks = wordHighlights{word: longWord}
	text = editor.NewBuffer(longWord + " " + longWord + "_x\n" + longWord).Snapshot()
	if word, start, end := wordAtSnapshot(text, text.Len()-50); word != longWord || start != text.Len()-len(longWord) || end != text.Len() {
		test.Fatal("光标邻域未包含完整标识符时应取回全词与正确的字节偏移")
	}
	marks.collect(text)
	if !slices.Equal(marks.starts, []int{0, 2*len(longWord) + 4}) {
		test.Fatalf("跨文本块和文末应按完整单词匹配：%v", marks.starts)
	}
}
