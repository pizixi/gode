package app

import (
	"errors"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// pTermCopyOnSelect 偏好:选择即复制(默认关,键与设置页 term.copyOnSelect 一致)。
const pTermCopyOnSelect = "term.copyOnSelect"

const (
	pTermScrollback   = "term.scrollback"
	minScrollback     = 500
	maxScrollback     = 50000
	defaultScrollback = 10000
)

func (a *App) termScrollback() int {
	if raw := a.prefs.Str(pTermScrollback, ""); raw != "" {
		value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil && !errors.Is(err, strconv.ErrRange) {
			return defaultScrollback
		}
		return int(min(max(value, minScrollback), maxScrollback))
	}
	return min(max(a.prefs.Int(pTermScrollback, defaultScrollback), minScrollback), maxScrollback)
}

func scrollbackInput(text string) (int, bool) {
	value, err := strconv.ParseUint(strings.TrimSpace(text), 10, 32)
	return int(value), err == nil && value >= minScrollback && value <= maxScrollback
}

func (a *App) setScrollback(value int) {
	if !a.persistPrefs() || value < minScrollback || value > maxScrollback {
		return
	}
	a.set.scrollbackDirty = false
	var stored any
	if value != defaultScrollback {
		stored = strconv.Itoa(value)
	}
	a.updateSettingPrefs(map[string]any{pTermScrollback: stored}, "终端回看", "应用行数")
}

func (a *App) applyScrollbackInput() {
	if value, valid := scrollbackInput(a.set.scrollbackText); valid && a.set.scrollbackDirty {
		a.setScrollback(value)
	}
}

func (a *App) scrollbackControl(ctx *ui.Context) {
	a.integerControl(ctx, integerSetting{
		key: pTermScrollback, inputKey: "scrollback-input", title: "回看行数", invalid: "请输入 500–50,000 的整数",
		text: &a.set.scrollbackText, dirty: &a.set.scrollbackDirty, current: a.termScrollback(),
		parse: scrollbackInput, apply: a.applyScrollbackInput,
	})
}

// termFontFamily 返回终端渲染用的字体链(MyGo 逗号分隔回退)。
func (a *App) termFontFamily() string {
	pref := a.prefs.Str("term.font", "")
	if strings.TrimSpace(pref) == "" {
		pref = a.codeFamilyForTerm() // 终端没单独选过字体:跟随编辑器的代码字体链(与 BaoCode 一致)
	}
	return buildTermFontChain(pref, a.prefs.Bool("term.nerdFallback", true))
}

func looksNerdFont(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "nerd") || strings.Contains(n, "powerline") ||
		strings.Contains(n, "meslo") || strings.Contains(n, "fira code nf")
}
