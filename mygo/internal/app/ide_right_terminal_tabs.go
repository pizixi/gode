package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"gode/internal/kit"
	"gode/internal/theme"
)

type rightTermRename struct {
	term *termPanel
	text string
}

func (a *App) rightTerminalNewButton(c *ui.Context) {
	tip := "打开终端"
	available := a.rightTerminalAvailable()
	if !available {
		tip = "请先打开项目文件夹"
	} else if a.ide.rightTerm != nil {
		tip = "新建终端"
	}
	kit.Ib(c.Key("right-term-new"), "plus", kit.IbOpt{Small: true, Tip: tip, Disabled: !available}).Shrink(0).OnClick(a.startRightTerminal)
}

func (a *App) rightTerminalTools(c *ui.Context) {
	a.rightTerminalNewButton(c)
	if a.ide.rightTerm != nil {
		button := kit.Ib(c.Key("right-term-more"), "more", kit.IbOpt{Small: true, Tip: "更多操作"}).Shrink(0)
		kit.MenuBtnOpen(button, &a.ide.rightTermMenu, a.rightTermMenu)
	}
}

func (a *App) rightTerminalTitles() []string {
	titles := make([]string, 0, len(a.ide.rightTerms))
	used := make(map[string]bool, len(a.ide.rightTerms))
	for index, panel := range a.ide.rightTerms {
		base := terminalSessionTitle(panel)
		if base == "" {
			base = terminalBaseName(panel.cwd, a.proj)
		}
		normalized := termNormalizeTitle(base)
		key, title := normalized, base
		for suffix := index + 1; used[key]; suffix++ {
			number := " " + itoa(suffix)
			key, title = normalized+number, base+number
		}
		used[key] = true
		titles = append(titles, title)
	}
	return titles
}

func rightTermTabRange(count, active int, available float32) (start, end int) {
	visible := max(1, int((available-theme.Px(20))/(termTabMinW+1)))
	end = min(count, max(visible, active+1))
	return max(0, end-visible), end
}

func (a *App) rightTerminalTabs(c *ui.Context) {
	panels := a.ide.rightTerms
	active := slices.Index(panels, a.ide.rightTerm)
	strip := ui.Row(c.Key("right-term-tabs")).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Center).Justify(ui.End).Gap(1).Clip()
	if active < 0 {
		return
	}
	available := strip.Bounds().W
	if available == 0 && len(panels) > 1 {
		c.Invalidate()
	}
	start, end := rightTermTabRange(len(panels), active, available)
	titles := a.rightTerminalTitles()
	var widths []float32
	if end-start > 1 {
		widths = termTabWidths(titles[start:end], available-theme.Px(20)-float32(end-start))
	}
	strip.Children(func() {
		for index := start; index < end; index++ {
			panel := panels[index]
			key := "right-term-chip-" + itoa(panel.rightID)
			width := float32(0)
			if widths != nil {
				width = widths[index-start]
			}
			if edit := a.ide.rightTermRename; edit != nil && edit.term == panel {
				a.rightTermRenameInput(c, key, titles[index], width, edit)
			} else {
				a.termSessionChip(c, key, titles[index], width, index == active).MinWidth(0).
					OnClick(func() { a.selectRightTerminal(panel) })
			}
			if index == active {
				kit.Ib(c.Key("right-term-close"), "x", kit.IbOpt{Small: true, Tip: "关闭这个终端"}).Shrink(0).
					OnClick(func() { a.askEndRightTerminal(panel) })
			}
		}
	})
}

func (a *App) rightTermMenu(menu *ui.Menu) {
	panels := a.ide.rightTerms
	current := a.ide.rightTerm
	menu.MaxWidth(theme.Px(308))
	if len(panels) > 1 {
		for index, title := range a.rightTerminalTitles() {
			panel := panels[index]
			item := menu.Item(title).Icon(kit.MenuIcon("terminal"))
			if current == panel {
				item.Trailing("✓")
			}
			if item.Chosen() {
				a.selectRightTerminal(panel)
			}
		}
		menu.Separator()
	}
	if menuItem(menu, "重命名…").Chosen() {
		a.beginRightTermRename(current)
	}
	if menuItem(menu, "关闭终端").Chosen() {
		a.askEndRightTerminal(current)
	}
}

func (a *App) beginRightTermRename(tp *termPanel) {
	if !a.visibleTerminal(tp) || tp.rightID == 0 {
		return
	}
	a.blurRightTerminal(tp)
	a.ide.rightTermRename = &rightTermRename{term: tp, text: tp.label}
	a.redraw()
}

func (a *App) rightTermRenameInput(c *ui.Context, key, title string, width float32, edit *rightTermRename) {
	row := ui.Row(c.Key(key + "-edit")).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(4)
	if width > 0 {
		row.MaxWidth(width)
	}
	row.Children(func() {
		kit.Ic(c, "terminal", kit.S12).TextColor(a.tk.Tx3)
		finish := func() {
			a.ide.rightTermRename = nil
			edit.term.focusIt = true
			a.redraw()
		}
		input := ui.TextInputBase(c.Key(key+"-name"), &edit.text).Grow(1).MinWidth(0).Height(theme.Px(22)).FontSize(theme.FsCap).
			Placeholder(title).Label("终端名称").AutoFocus().OnSubmit(func() {
			edit.term.label = strings.TrimSpace(edit.text)
			log.Info("重命名右侧终端", "会话", edit.term.rightID)
			finish()
		})
		input.OnShortcut(0, ui.KeyEscape, finish)
	})
}
