package app

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/kit"
)

func TestSettingsDriveBehavior(t *testing.T) {
	app, tester := demoIDE(t)
	app.prefs.Set(pMotion, false)
	app.applyPrefs()
	if kit.MotionOn() {
		t.Fatal("关闭动效后不应有动效")
	}
	app.prefs.Reset(pMotion)
	app.applyPrefs()
	if !kit.MotionOn() {
		t.Fatal("恢复动效后应重新启用")
	}
	app.ide.openFile("src/router.rs", true)
	tester.Frame()
	tab := app.ide.cur()
	app.prefs.Set(pEdWrap, true)
	app.prefs.Set(pEdNumbers, false)
	app.prefs.Set(pEdIndent, 0)
	tester.Frame()
	if !tab.st.SoftWrap || tab.st.LineNumbers != editor.LineNumbersOff || tab.st.TabSize != 2 {
		t.Fatalf("编辑器偏好没生效：折行=%v 行号=%v 缩进=%d", tab.st.SoftWrap, tab.st.LineNumbers, tab.st.TabSize)
	}
	app.prefs.Set(pTermFont, 14)
	app.applyPrefs()
	if termFont != 14 {
		t.Fatalf("终端字号应为 14：%v", termFont)
	}
	app.prefs.Reset(pTermFont)
	app.applyPrefs()
	app.prefs.Set(pEdAutosave, 2)
	tester.Frame()
	tab.buf.Reset("// 改动\n" + tab.buf.String())
	if !tab.dirty() {
		t.Fatal("应有未保存修改")
	}
	app.ide.openFile("Cargo.toml", true)
	tester.Frame()
	tester.Frame()
	if tab.dirty() {
		t.Fatal("切走后应自动保存")
	}
}

func TestIndentPreferenceKeepsLegacyValues(test *testing.T) {
	app := New(Options{Demo: true})
	tab := &ideTab{st: &editor.State{}}
	for _, sample := range []struct {
		value int
		style editor.IndentStyle
		width int
	}{{0, editor.IndentSpaces, 2}, {1, editor.IndentSpaces, 4}, {2, editor.IndentTabs, 4}, {3, editor.IndentSpaces, 8}, {99, editor.IndentDetect, 0}} {
		app.prefs.Set(pEdIndent, sample.value)
		got := app.editorIndent(tab)
		if got.Style != sample.style || got.Width != sample.width {
			test.Fatalf("旧值 %d 解析为 %+v", sample.value, got)
		}
	}
	app.setIndentPreference(indentChoices[2])
	if app.prefs.Int(pEdIndent, -1) != 1 || app.indentStatus(tab) != "空格:4" {
		test.Fatal("从设置选择四空格应明确保存，而不是恢复自动")
	}
	tab.rules = fileRules{width: 8}
	if got := app.editorIndent(tab); got.Style != editor.IndentSpaces || got.Width != 8 {
		test.Fatalf("项目只覆盖宽度时应保留显式风格：%+v", got)
	}
	tab.rules = fileRules{}
	app.resetPref(setRow{key: pEdIndent})
	if app.prefs.Has(pEdIndent) || app.editorIndent(tab).Style != editor.IndentDetect || app.indentStatus(tab) != "自动缩进" {
		test.Fatal("恢复默认应删除缩进偏好并启用正文检测")
	}
}

func TestJSONIndentUsesFileAndProjectStyle(test *testing.T) {
	app := New(Options{Demo: true})
	tab := &ideTab{}
	for _, unit := range []string{"  ", "    ", "\t"} {
		original := "{\n" + unit + `"示例": true` + "\n}\n"
		formatted, _, err := builtinFormat("示例.json", original, app.formatIndent(tab))
		if err != nil || formatted != original {
			test.Fatalf("自动格式化没有保留缩进 %q：%q，%v", unit, formatted, err)
		}
	}
	tab.rules = fileRules{indent: editor.IndentTabs, width: 8}
	if got := jsonIndentUnit("{}", app.formatIndent(tab)); got != "\t" {
		test.Fatalf("项目要求 Tab，不能将显示宽度作为空格数：%q", got)
	}
}
