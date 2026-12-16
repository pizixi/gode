package app

import "testing"

func TestProjectEditorOptions(t *testing.T) {
	a := New(Options{SessionHome: t.TempDir()})
	first, second := t.TempDir(), t.TempDir()
	a.SetProject(first)
	key := a.projectOptions[pEdAutosave]
	a.updateSettingPrefs(map[string]any{key: 2, a.projectOptions[pFileNesting]: true, a.projectOptions[pLocalHistory]: false}, "当前项目", "设置")
	if a.autosaveMode() != 2 || !a.fileNesting() || a.historyWriter() != nil {
		t.Fatal("项目覆盖未应用")
	}
	a.SetProject(second)
	if a.autosaveMode() != 1 || a.fileNesting() || a.historyWriter() == nil {
		t.Fatal("其他项目应跟随全局")
	}
	a.SetProject(first)
	if a.autosaveMode() != 2 || !a.fileNesting() {
		t.Fatal("返回项目应恢复设置")
	}
	a.updateSettingPrefs(map[string]any{key: nil}, "当前项目", "重置")
	if a.autosaveMode() != 1 || a.prefs.Has(key) {
		t.Fatal("重置应移除覆盖")
	}
}
