package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/product"
	"gode/internal/theme"
)

const (
	titleAppMenu  = "Gode"
	titleOverflow = "应用菜单"
)

type titleMenuState struct {
	items           []*mygo.MenuItem
	open, requested string
	bounds          ui.Rect
	editable, text  bool
	terminal        *termPanel
}

func (a *App) titleMenuSurface(panel ui.Element) ui.Element {
	tokens := a.tk
	radius := theme.Px(12)
	panel.NoShadow().Radius(radius).Background(tokens.Raised).Border(1, tokens.Bd2).Padding(theme.Px(6))
	if a.look.contrast {
		return panel.BorderColor(tokens.Tx2)
	}
	for _, shadow := range tokens.Shadow2() {
		panel.Shadow(shadow.X, shadow.Y, shadow.Blur, shadow.Spread, shadow.Color)
	}
	if tokens.Glass() {
		kit.Float(panel).BorderColor(tokens.Tone().RimLo)
		kit.GlassSheen(panel, radius)
	}
	return panel
}

func (a *App) titleUtilityMenu(panel, anchor ui.Element) ui.Element {
	width := min(theme.Px(320), max(1, a.winW-theme.Px(16)))
	a.titleMenuSurface(panel).Width(width).AttachTo(anchor, ui.AnchorBottomRight, ui.AnchorTopRight).Margin(theme.Px(5), 0, 0, 0)
	return a.popIn(panel)
}

func (a *App) titleMenuHeader(c *ui.Context, icon, title string, right func()) {
	ui.Row(c).Gap(8).Padding(6, 8, 9, 8).Margin(0, 0, 3, 0).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(a.tk.Bd1).Children(func() {
		kit.Ic(c, icon, kit.S14).TextColor(a.tk.Ac)
		ui.Text(c, title).FontWeight(600).Shrink(0)
		right()
	})
}

func (a *App) windowsTitleMenus(c *ui.Context, compact, small bool) {
	menus := &a.winMenus
	if len(menus.items) == 0 && a.win == nil && a.runDemo {
		menus.items = mygo.NewMenu(a.appMenuItems(nil)).Items()
	}
	if len(menus.items) == 0 {
		return
	}
	if menus.open == "" {
		menus.editable = c.FocusTakesText()
		menus.text = menus.editable || a.ide.cz.focusKnown && a.ide.cz.focus == zoneEditor
		menus.terminal = nil
		if a.visibleTerminal(a.termFocus) {
			menus.terminal = a.termFocus
		}
	}
	if menus.open != "" && (menus.open == titleOverflow) != compact {
		menus.open = ""
	}
	requested := menus.requested
	menus.requested = ""
	if requested != "" {
		if compact {
			requested = titleOverflow
		} else if !slices.ContainsFunc(menus.items, func(group *mygo.MenuItem) bool { return group.Label == requested }) {
			requested = "文件"
		}
	}
	colors := *c.Theme()
	colors.Background = a.tk.Raised
	colors.Accent = a.tk.AcSoft.Over(a.tk.Raised)
	colors.AccentText = a.tk.AcTx
	colors.SurfaceHover = colors.Accent
	if a.tk.Glass() {
		colors.Accent, colors.SurfaceHover = a.tk.Tone().Sel, a.tk.Tone().Sel
		colors.AccentText = a.tk.Tx1
	}
	if a.look.contrast {
		colors.Accent, colors.AccentText = a.tk.Ac, a.tk.OnAc
		colors.SurfaceHover = a.tk.Fill2
	}
	ui.Themed(c.Key("title-menu-theme"), &colors).Background(ui.Transparent).Shrink(0).Children(func() {
		row := ui.Row(c.Key("windows-title-menus")).AlignItems(ui.Center).Shrink(0)
		menus.bounds = row.Bounds()
		row.Children(func() {
			if compact {
				button := kit.Ib(c.Key("all"), "more", kit.IbOpt{Tip: titleOverflow + " Alt / F10", On: menus.open == titleOverflow, Small: small})
				a.bindTitleMenu(button, titleOverflow, requested, menus.items)
				return
			}
			for _, group := range menus.items {
				button := kit.Btn(c.Key(group.Label), group.Label, kit.BtnOpt{Variant: kit.BtnGhost}).PaddingX(6)
				if menus.open == group.Label {
					button.Background(colors.Accent).TextColor(colors.AccentText)
				}
				a.bindTitleMenu(button, group.Label, requested, group.Submenu)
			}
		})
	})
}

func (a *App) bindTitleMenu(button ui.Element, label, requested string, items []*mygo.MenuItem) {
	menus := &a.winMenus
	wasOpen := menus.open == label
	open := wasOpen
	if requested != "" {
		open = requested == label
	}
	button.KeepFocus().Label(label).PopoverMenuButton(func(menu *ui.Menu) {
		a.titleMenuItems(menu, items)
	}, ui.PopoverMenuButtonOptions{
		Open: &open,
		Panel: func(panel ui.Element) {
			a.titleMenuSurface(panel).MinWidth(theme.Px(232))
		},
		Item: func(row ui.Element) {
			row.Padding(theme.Px(6), theme.Px(9)).Gap(theme.Px(8)).Radius(theme.Px(7)).MinHeight(theme.Px(30))
		},
	})
	if open {
		menus.open = label
		if !wasOpen {
			a.popup = ""
			nwLog.Info("打开应用菜单", "菜单", label)
		}
	} else if wasOpen {
		menus.open = ""
	}
}

func (a *App) titleMenuItems(menu *ui.Menu, items []*mygo.MenuItem) {
	menu.MaxWidth(theme.Px(308))
	for _, item := range items {
		if item.Hidden {
			continue
		}
		if item.Type == mygo.MenuItemSeparator {
			menu.Separator()
			continue
		}
		var row *ui.MenuItem
		if len(item.Submenu) > 0 {
			row = menu.Submenu(item.Label, func(sub *ui.Menu) { a.titleMenuItems(sub, item.Submenu) })
		} else {
			row = menu.Item(item.Label)
		}
		row.Disabled(item.Disabled || a.titleEditDisabled(item.Role)).Tooltip(item.ToolTip).Subtitle(item.Subtitle)
		if icon := titleMenuIcon(item); icon != "" {
			row.Icon(kit.MenuIcon(icon))
		}
		shortcut := item.Accelerator
		if a.winMenus.terminal != nil {
			switch item.Role {
			case mygo.RoleCopy:
				shortcut = "Ctrl+Shift+C"
			case mygo.RolePaste:
				shortcut = "Ctrl+Shift+V"
			case mygo.RoleSelectAll:
				shortcut = ""
			}
		}
		if mods, key, ok := titleMenuShortcut(shortcut); ok {
			row.Shortcut(mods, key)
		}
		if item.Label == "切换右侧面板" {
			row.Trailing(a.shortcutDisplay("rightPanel"))
		}
		if row.Chosen() {
			a.invokeTitleMenu(item)
		}
	}
}

func (a *App) invokeTitleMenu(item *mygo.MenuItem) {
	terminal := a.winMenus.terminal
	run := func() {
		win := a.win
		if win != nil && win.IsDestroyed() {
			return
		}
		switch item.Role {
		case mygo.RoleQuit:
			if win != nil {
				mygo.App.Quit()
			}
		case mygo.RoleMinimize:
			if win != nil {
				win.Minimize()
			}
		case mygo.RoleToggleFullScreen:
			if win != nil {
				win.ToggleFullScreen()
			}
		default:
			if item.Click != nil {
				item.Click(item, win)
			} else if win != nil && isTitleEditRole(item.Role) {
				if terminal != nil {
					a.runTitleTerminalEdit(terminal, item.Role)
				} else {
					runTitleEdit(win, item.Role)
				}
			}
		}
	}
	if a.win != nil {
		a.win.Update(run)
	} else {
		run()
	}
}

func (a *App) titleEditDisabled(role mygo.MenuRole) bool {
	if !isTitleEditRole(role) {
		return false
	}
	if terminal := a.winMenus.terminal; terminal != nil {
		switch role {
		case mygo.RoleCopy:
			return !terminal.sel.on
		case mygo.RolePaste:
			return terminal.t == nil
		case mygo.RoleSelectAll:
			return terminal.scr == nil
		default:
			return true
		}
	}
	if role == mygo.RoleCopy || role == mygo.RoleSelectAll {
		return !a.winMenus.text
	}
	return !a.winMenus.editable
}

func (a *App) runTitleTerminalEdit(terminal *termPanel, role mygo.MenuRole) {
	if !a.visibleTerminal(terminal) {
		return
	}
	switch role {
	case mygo.RoleCopy:
		if text := terminal.selectedText(); text != "" {
			a.svc.WriteClipboard(text)
			a.toast = "已复制选中的终端文字"
		}
	case mygo.RolePaste:
		if terminal.t != nil {
			if text := a.svc.ReadClipboard(); text != "" {
				a.termPaste(terminal, text)
			}
		}
	case mygo.RoleSelectAll:
		terminal.selectAll()
	}
}

func titleMenuShortcut(accelerator string) (mods ui.Modifiers, key ui.Key, ok bool) {
	parts := strings.Split(accelerator, "+")
	for _, part := range parts[:len(parts)-1] {
		switch part {
		case "CmdOrCtrl", "Ctrl":
			mods |= ui.Ctrl
		case "Shift":
			mods |= ui.Shift
		case "Alt":
			mods |= ui.Alt
		}
	}
	name := parts[len(parts)-1]
	if len(name) == 1 && name[0] >= 'A' && name[0] <= 'Z' {
		return mods, ui.KeyA + ui.Key(name[0]-'A'), true
	}
	if name == "F11" {
		return mods, ui.KeyF11, true
	}
	return 0, 0, false
}

func isTitleEditRole(role mygo.MenuRole) bool {
	switch role {
	case mygo.RoleUndo, mygo.RoleRedo, mygo.RoleCut, mygo.RoleCopy, mygo.RolePaste, mygo.RoleDelete, mygo.RoleSelectAll:
		return true
	}
	return false
}

func titleMenuIcon(item *mygo.MenuItem) string {
	switch item.Role {
	case mygo.RoleUndo:
		return "undo"
	case mygo.RoleRedo:
		return "refresh"
	case mygo.RoleCut:
		return "clip"
	case mygo.RoleCopy:
		return "copy"
	case mygo.RolePaste:
		return "fileText"
	case mygo.RoleDelete:
		return "trash"
	case mygo.RoleSelectAll:
		return "check"
	case mygo.RoleMinimize:
		return "minus"
	case mygo.RoleToggleFullScreen:
		return "max"
	case mygo.RoleQuit:
		return "x"
	}
	if item.Subtitle != "" {
		return "folder"
	}
	return titleMenuIcons[item.Label]
}

var titleMenuIcons = map[string]string{
	titleAppMenu: "mark", "文件": "folder", "编辑": "edit", "视图": "eye", "窗口": "layout", "帮助": "info",
	"关于 " + product.Name: "info", "设置…": "gear", "打开文件…": "file", "打开文件夹…": "folderOpen", "新建窗口": "plus",
	"打开最近的项目": "history", "尚无最近项目": "history", "关闭": "x", "关闭窗口": "x", "命令面板…": "cmd",
	"搜索": "search", "源代码管理": "branch", "快捷键": "kbd", "检查更新": "refresh", "隐私与诊断": "shield",
	"切换右侧面板": "panelR", "在右侧显示文件树": "folder", "在右侧打开终端": "terminal",
}

func (a *App) demoWindowTitleMenu(label string) {
	if label == "" || label == "all" {
		label = titleOverflow
	}
	a.winMenus.requested = label
}
