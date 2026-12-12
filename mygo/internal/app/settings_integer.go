package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

type integerSetting struct {
	key, inputKey, title, invalid string
	text                          *string
	dirty                         *bool
	current                       int
	parse                         func(string) (int, bool)
	apply                         func()
}

func (a *App) integerControl(ctx *ui.Context, field integerSetting) {
	if !*field.dirty {
		*field.text = strconv.Itoa(field.current)
	}
	value, valid := field.parse(*field.text)
	message := ""
	if !valid {
		message = field.invalid
	}
	readOnly := !a.persistPrefs()
	ui.Row(ctx).Gap(6).AlignItems(ui.Start).Children(func() {
		kit.Field(ctx, field.key, kit.FieldOpt{Err: message}, func(box ui.Element) {
			box.Width(theme.Px(90)).Grow(0)
			input := ui.TextInputBase(ctx.Key(field.inputKey), field.text).Label(field.title).Grow(1).MinWidth(0).Disabled(readOnly)
			input.OnChange(func() { *field.dirty = true })
			if !input.Composing() {
				input.OnSubmit(field.apply)
				if *field.dirty {
					input.OnShortcut(0, ui.KeyEscape, func() { *field.dirty = false })
				}
			}
		})
		kit.Btn(ctx, "应用", kit.BtnOpt{Small: true, Disabled: readOnly || !valid || value == field.current}).OnClick(field.apply)
	})
}

const (
	pWorkspaceDiagLimit       = "lsp.workspaceDiagLimit"
	defaultWorkspaceDiagLimit = 2000
)

func scanLimitInput(text string) (int, bool) {
	value, err := strconv.ParseUint(strings.TrimSpace(text), 10, 32)
	return int(value), err == nil && value > 0 && value <= projectFileLimit
}

func (a *App) workspaceDiagLimit() int {
	if text := a.prefs.Str(pWorkspaceDiagLimit, ""); text != "" {
		if value, valid := scanLimitInput(text); valid {
			return value
		}
	}
	if value := a.prefs.Int(pWorkspaceDiagLimit, 0); value > 0 && value <= projectFileLimit {
		return value
	}
	return defaultWorkspaceDiagLimit
}

func (a *App) setWorkspaceDiagLimit(value int) {
	if !a.persistPrefs() || value < 1 || value > projectFileLimit {
		return
	}
	a.set.scanLimitDirty = false
	var stored any
	if value != defaultWorkspaceDiagLimit {
		stored = value
	}
	a.updateSettingPrefs(map[string]any{pWorkspaceDiagLimit: stored}, "偏好", pWorkspaceDiagLimit)
}

func (a *App) applyScanLimitInput() {
	if value, valid := scanLimitInput(a.set.scanLimitText); valid && a.set.scanLimitDirty {
		a.setWorkspaceDiagLimit(value)
	}
}

func (a *App) workspaceLimitControl(ctx *ui.Context) {
	a.integerControl(ctx, integerSetting{
		key: pWorkspaceDiagLimit, inputKey: "scan-limit", title: "工作区扫描文件上限", invalid: "请输入 1–5,000 的整数",
		text: &a.set.scanLimitText, dirty: &a.set.scanLimitDirty, current: a.workspaceDiagLimit(),
		parse: scanLimitInput, apply: a.applyScanLimitInput,
	})
}
