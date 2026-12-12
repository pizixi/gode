package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
)

const settingTextDelay = 350 * time.Millisecond

type settingSaveState struct {
	revision, saved uint64
	saving          bool
	subject         string
	due             time.Time
	afterSave       func()
}

func (a *App) updateSettingText(key string, value any) {
	if !a.persistPrefs() || !a.prefs.Update(map[string]any{key: value}) {
		return
	}
	state := &a.settingSave
	state.revision++
	state.subject = "偏好"
	state.due = a.now().Add(settingTextDelay)
	setLog.Debug("编辑设置文本", "key", key)
}

func (a *App) settingSaveTick(ctx *ui.Context) {
	due := a.settingSave.due
	if due.IsZero() {
		return
	}
	if remaining := due.Sub(a.now()); remaining > 0 && a.screen == ScreenSettings {
		ctx.After(remaining)
		return
	}
	setLog.Info("合并保存文本设置")
	a.saveSettingPrefs()
}

func (a *App) updateSettingPrefs(patch map[string]any, subject, action string) {
	if !a.persistPrefs() || !a.prefs.Update(patch) {
		return
	}
	a.queueSettingSave(subject, action)
}

func (a *App) queueSettingSave(subject, action string) {
	a.settingSave.revision++
	a.settingSave.subject = subject
	setLog.Info("修改设置", "类别", subject, "操作", action)
	a.saveSettingPrefs()
}

func (a *App) afterSettingsSaved(next func()) {
	extraPending := a.set.kbSaved < a.set.kbRev || a.look.saving || a.look.savePending || a.look.saveError
	if !a.persistPrefs() || a.settingSave.saved == a.settingSave.revision && !extraPending {
		next()
		return
	}
	a.settingSave.afterSave = next
	a.queueSettingSave("偏好", "重启前写回")
}

func (a *App) saveSettingPrefs() {
	state := &a.settingSave
	state.due = time.Time{}
	if !a.persistPrefs() || state.saving {
		return
	}
	state.saving = true
	store, revision := a.prefs, state.revision
	a.bg("保存偏好设置", func() func() {
		err := store.Save()
		return func() {
			state.saving = false
			if err == nil {
				state.saved = revision
			}
			if revision != state.revision {
				if state.due.IsZero() {
					a.saveSettingPrefs()
				}
				return
			}
			next := state.afterSave
			state.afterSave = nil
			if err != nil {
				a.settingSaveWarning(state.subject)
			} else if next != nil {
				next()
			}
		}
	})
}

func (a *App) settingSaveWarning(subject string) {
	a.noticeWarn(subject+"设置未保存", "请检查设置目录权限后重试。", []noticeAction{{label: "重试保存", run: a.saveSettingPrefs}})
}

func (a *App) SavePendingSettingPrefs() {
	if a.persistPrefs() && a.settingSave.saved < a.settingSave.revision {
		_ = a.prefs.Save()
	}
}

// applyCheapPrefs 把零成本高收益的设置偏好套到运行时(applyBehavior 末尾调用)。
func (a *App) applyCheapPrefs() {
	a.ApplyDiagPrefs()
	// 终端回看行数等仅影响新终端,此处只记日志
	if a.prefs.Has(pTermScrollback) {
		setLog.Debug("终端回看行数偏好已更新", "scrollback", a.termScrollback())
	}
	// 搜索 / 监视忽略:editor.ignore 在搜索模块读取(见 ide_search)
	if a.prefs.Has("editor.ignore") {
		setLog.Debug("忽略规则偏好已更新")
	}
	// 括号与语法类偏好:编辑器接线待 B5;动效已处理
	_ = kit.MotionOn()
}
