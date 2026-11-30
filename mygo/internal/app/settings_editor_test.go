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
