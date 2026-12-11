package app

import (
	"gode/internal/kit"
)

func (a *App) updateSettingPrefs(patch map[string]any, subject, action string) {
	if !a.persistPrefs() || !a.prefs.Update(patch) {
		return
	}
	a.set.prefRev++
	a.set.prefSubject = subject
	setLog.Info("修改设置", "类别", subject, "操作", action)
	a.saveSettingPrefs()
}

func (a *App) saveSettingPrefs() {
	if !a.persistPrefs() || a.set.prefSaving {
		return
	}
	a.set.prefSaving = true
	store, revision := a.prefs, a.set.prefRev
	a.bg("保存偏好设置", func() func() {
		err := store.Save()
		return func() {
			a.set.prefSaving = false
			if err == nil {
				a.set.prefSaved = revision
			}
			if revision != a.set.prefRev {
				a.saveSettingPrefs()
			} else if err != nil {
				a.settingSaveWarning(a.set.prefSubject)
			}
		}
	})
}

func (a *App) settingSaveWarning(subject string) {
	a.noticeWarn(subject+"设置未保存", "请检查设置目录权限后重试。", []noticeAction{{label: "重试保存", run: a.saveSettingPrefs}})
}

func (a *App) SavePendingSettingPrefs() {
	if a.persistPrefs() && a.set.prefSaved < a.set.prefRev {
		_ = a.prefs.Save()
	}
}

// applyCheapPrefs 把零成本高收益的设置偏好套到运行时(applyBehavior 末尾调用)。
func (a *App) applyCheapPrefs() {
	a.ApplyDiagPrefs()
	// 终端回看行数等仅影响新终端,此处只记日志
	if a.prefs.Has("term.scrollback") {
		setLog.Debug("终端回看行数偏好已更新", "scrollback", a.prefs.Str("term.scrollback", ""))
	}
	// 搜索 / 监视忽略:editor.ignore 在搜索模块读取(见 ide_search)
	if a.prefs.Has("editor.ignore") {
		setLog.Debug("忽略规则偏好已更新")
	}
	// 括号与语法类偏好:编辑器接线待 B5;动效已处理
	_ = kit.MotionOn()
}
