package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"gode/internal/kit"
)

const indentFollow = -1

type indentChoice struct {
	value int
	label string
	style editor.IndentStyle
	width int
}

var indentChoices = [...]indentChoice{
	{indentFollow, "自动检测", editor.IndentDetect, 0},
	{0, "2 空格", editor.IndentSpaces, 2},
	{1, "4 空格", editor.IndentSpaces, 4},
	{3, "8 空格", editor.IndentSpaces, 8},
	{2, "Tab", editor.IndentTabs, 4},
}

func (a *App) indentPreference() indentChoice {
	value := a.prefs.Int(pEdIndent, indentFollow)
	for _, choice := range indentChoices {
		if choice.value == value {
			return choice
		}
	}
	return indentChoices[0]
}

func (a *App) editorIndent(tab *ideTab) editor.Indentation {
	choice := a.indentPreference()
	if tab.rules.width > 0 {
		choice.width = tab.rules.width
	}
	if tab.rules.indent != editor.IndentAuto {
		choice.style = tab.rules.indent
	}
	return editor.Indentation{Style: choice.style, Width: choice.width}
}

func languageIndentWidth(tab *ideTab) int {
	if tab.buf != nil {
		if language := tab.buf.Language(); language != nil && language.TabSize > 0 {
			return language.TabSize
		}
	}
	return 4
}

func (a *App) indentStatus(tab *ideTab) string {
	indent := a.editorIndent(tab)
	switch indent.Style {
	case editor.IndentTabs:
		return "Tab"
	case editor.IndentSpaces:
		if indent.Width == 0 {
			indent.Width = languageIndentWidth(tab)
		}
		return "空格:" + itoa(indent.Width)
	default:
		if indent.Width > 0 {
			return "自动缩进 · 宽 " + itoa(indent.Width)
		}
		return "自动缩进"
	}
}

func (a *App) setIndentPreference(choice indentChoice) {
	var value any
	if choice.value != indentFollow {
		value = choice.value
	}
	a.updateSettingPrefs(map[string]any{pEdIndent: value}, "缩进", choice.label)
}

func (a *App) indentPicker(ctx *ui.Context) {
	kit.MenuBtn(kit.Btn(ctx, a.indentPreference().label+"  ▾", kit.BtnOpt{Small: true, Tip: "全局缩进偏好", Disabled: !a.persistPrefs()}), a.indentOptionsMenu)
}

func (a *App) indentOptionsMenu(menu *ui.Menu) {
	selected := a.indentPreference()
	for _, choice := range indentChoices {
		if menuItem(menu, choice.label).Radio(choice == selected).Disabled(!a.persistPrefs()).Chosen() {
			a.setIndentPreference(choice)
		}
	}
}

func (a *App) indentMenu(m *ui.Menu) {
	if tab := a.ide.cur(); tab != nil {
		menuItem(m, a.indentSource(tab)).Disabled(true)
		if menuItem(m, "重新读取项目规则").Chosen() {
			a.refreshProjectRules()
		}
		m.Separator()
	}
	a.indentOptionsMenu(m)
}
