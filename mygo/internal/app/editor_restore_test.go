package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreEnabled(t *testing.T) {
	app := New(Options{})
	if !app.RestoreEnabled() {
		t.Fatal("默认应开启恢复")
	}
	app.prefs.Set(pRestore, false)
	if app.RestoreEnabled() {
		t.Fatal("关闭后应不再恢复")
	}
	app.prefs.Reset(pRestore)
	app.secondary = true
	if app.RestoreEnabled() || New(Options{Demo: true}).RestoreEnabled() {
		t.Fatal("从属窗口与演示不应读写主窗口状态")
	}
}

func TestWindowStateRoundTrip(t *testing.T) {
	t.Setenv("GODE_HOME", t.TempDir())
	project := t.TempDir()
	for _, name := range []string{"README.md", "guide.md"} {
		if err := os.WriteFile(filepath.Join(project, name), []byte("# 示例\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	src := New(Options{})
	src.SetProject(project)
	project = src.proj
	src.ide.openFile("README.md", true)
	src.ide.openFile("guide.md", true)
	src.ide.tabByPath("README.md").mdMode = mdSource
	src.ide.splitDir, src.ide.splitFrac, src.ide.paneSel = 1, 0.4, 1
	src.openSharedInPane(1, src.ide.tabByPath("guide.md"))
	src.ide.open = map[string]bool{"docs": true, "mygo": false}
	src.nav, src.ide.bottomTab = "scm", "output"
	src.SaveRuntimeState()
	dst := New(Options{})
	if !dst.ApplySavedRuntime() {
		t.Fatal("未恢复窗口状态")
	}
	if dst.proj != project || dst.nav != "scm" || dst.ide.bottomTab != "output" {
		t.Fatal("项目、导航或底部面板未恢复")
	}
	if dst.ide.splitDir != 1 || dst.ide.splitFrac != 0.4 || len(dst.ide.tabs2) == 0 {
		t.Fatal("编辑器拆分未恢复")
	}
	if dst.ide.tabByPath("README.md").mdMode != mdSource || !dst.ide.open["docs"] || dst.ide.open["mygo"] {
		t.Fatal("Markdown 视图或文件树展开状态未恢复")
	}
}
