package app

import (
	"crypto/sha256"
	"fmt"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
)

const pLocalHistory = "editor.localHistory"

var projectChoices = []struct{ key, title string }{
	{pEdAutosave, "项目自动保存"}, {pFmtSave, "保存时格式化"}, {"editor.codelens", "CodeLens"}, {pFileNesting, "嵌套关联文件"}, {pLocalHistory, "记录本地历史"},
}

func (a *App) bindProjectOptions() {
	a.projectOptions = nil
	if a.proj == "" && a.ws == nil && !a.runDemo {
		return
	}
	key := a.runtimeKey()
	if a.runDemo && a.proj == "" {
		key = "demo:" + key
	}
	prefix := fmt.Sprintf("project.%x.", sha256.Sum256([]byte(key)))
	a.projectOptions = make(map[string]string, len(projectChoices))
	for _, choice := range projectChoices {
		a.projectOptions[choice.key] = prefix + choice.key
	}
}

func (a *App) projectBool(key string, fallback bool) bool {
	if local := a.projectOptions[key]; local != "" && a.prefs.Has(local) {
		return a.prefs.Bool(local, fallback)
	}
	return a.prefs.Bool(key, fallback)
}

func (a *App) autosaveMode() int {
	global := a.prefs.Int(pEdAutosave, 1)
	if key := a.projectOptions[pEdAutosave]; key != "" {
		if mode := a.prefs.Int(key, global); mode >= 0 && mode <= 2 {
			return mode
		}
	}
	return global
}

func (a *App) historyWriter() *fileHistory {
	if a.history == nil || !a.projectBool(pLocalHistory, true) {
		return nil
	}
	return a.history
}

func projectOptionsBody(a *App, c *ui.Context) {
	if len(a.projectOptions) == 0 || !a.persistPrefs() {
		ui.Text(c, "在主窗口打开项目后可独立设置").Padding(10, 12).TextColor(a.tk.Tx3)
		return
	}
	for i, choice := range projectChoices {
		key := a.projectOptions[choice.key]
		items := []kit.SegItem{{Text: "跟随全局"}, {Text: "关"}, {Text: "开"}}
		selected := 0
		if choice.key == pEdAutosave {
			items = []kit.SegItem{{Text: "跟随全局"}, {Text: "关"}, {Text: "延时"}, {Text: "失焦"}}
			if a.prefs.Has(key) {
				selected = a.autosaveMode() + 1
			}
		} else if a.prefs.Has(key) {
			selected = 1
			if a.prefs.Bool(key, false) {
				selected = 2
			}
		}
		rowBox(a, c, i == 0, 38).Children(func() {
			desc := ""
			if i == 0 {
				desc = a.projLabel()
			}
			titled(a, c, choice.title, desc, false)
			if pick := kit.Seg(c, items, selected, kit.SegOpt{Key: key}); pick >= 0 && pick != selected {
				var value any
				if pick > 0 {
					if choice.key == pEdAutosave {
						value = pick - 1
					} else {
						value = pick == 2
					}
				}
				a.updateSettingPrefs(map[string]any{key: value}, "当前项目", choice.key)
			}
		})
	}
}
