package app

import (
	"cmp"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

func (a *App) completionInput(tab *ideTab, event ui.InputEvent) bool {
	session := a.completion
	if session == nil || session.tab != tab {
		return false
	}
	if event.Kind == ui.InputPointerDown || event.Kind == ui.InputText || event.Kind == ui.InputCommand || !a.currentCompletion(session) {
		a.closeCompletion()
		return false
	}
	if event.Kind != ui.InputKeyDown || event.Mods != 0 {
		return false
	}
	if event.Key == ui.KeyEscape {
		a.closeCompletion()
		return true
	}
	count := len(session.items)
	if count == 0 {
		return false
	}
	switch event.Key {
	case ui.KeyUp, ui.KeyDown:
		step := 1
		if event.Key == ui.KeyUp {
			step = -1
		}
		session.selected = (session.selected + count + step) % count
		session.list.ScrollIntoView(session.selected)
	case ui.KeyTab, ui.KeyEnter:
		a.acceptCompletion(session, session.selected)
	default:
		return false
	}
	return true
}

func (a *App) completionOverlay(c *ui.Context, tab *ideTab, view ui.Element) {
	session := a.completion
	if session == nil || session.tab != tab || !a.currentCompletion(session) {
		return
	}
	if !session.due.IsZero() {
		if delay := session.due.Sub(a.now()); delay > 0 {
			c.After(delay)
		} else {
			run := session.onDue
			session.due, session.onDue = time.Time{}, nil
			run()
		}
	}
	if session != a.completion || len(session.items) == 0 && session.message == "" {
		return
	}
	caret, ok := tab.st.Rect(session.req.Offset)
	bounds := view.Bounds()
	if !ok || bounds.H > 0 && (caret.Y+caret.H < 0 || caret.Y >= bounds.H) {
		return
	}
	anchor := ui.Box(c.Key("completion-anchor")).Absolute().Left(caret.X).Top(caret.Y).Size(1, caret.H).PassThrough()
	ui.Overlay(c, func() {
		panel := ui.Column(c.Key("completion-menu")).AttachTo(anchor, ui.AnchorBottomLeft, ui.AnchorTopLeft).KeepFocus().Role(ui.RoleList).Label("代码补全")
		a.popPanel(panel, min(theme.Px(340), max(1, a.winW-12))).Children(func() {
			if session.message != "" {
				ui.Row(c).Padding(4, 6).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, session.message).Grow(1).TextColor(a.tk.Tx2)
					if session.failed {
						kit.Btn(c, "重新补全", kit.BtnOpt{Small: true}).KeepFocus().OnClick(func() {
							if a.currentCompletion(session) {
								req := session.req
								req.Explicit = true
								a.completeAt(tab, req)
							}
						})
					}
				})
				return
			}
			ui.List(c, &session.list, len(session.items), func(index int) {
				item := session.items[index]
				selected := index == session.selected
				row := kit.RowEl(c.Key(index), selected).Height(theme.Px(24)).KeepFocus().Justify(ui.Start).Role(ui.RoleListItem).Label(item.Label).Selected(selected)
				row.OnClick(func() { a.acceptCompletion(session, index) }).Children(func() {
					ui.Text(c, lspKind(item.Kind).Icon()).Width(14).TextColor(a.tk.AcTx)
					ui.Text(c, item.Label).Font(theme.CodeFont()).SingleLine().MinWidth(0)
					ui.Box(c).Grow(1)
					if len(item.AdditionalTextEdits) > 0 {
						kit.Tag(c, "附加编辑", kit.KAc)
					}
					ui.Text(c, cmp.Or(item.LabelDetails.Description, item.Detail)).SingleLine().Shrink(1).TextColor(a.tk.Tx3).FontSize(theme.FsCap)
				})
			}).Height(theme.Px(float32(min(8, len(session.items)) * 24)))
			if detail := session.items[session.selected].Doc(); detail != "" {
				ui.Text(c, detail).SingleLine().Padding(2, 6).Tooltip(detail).FontSize(theme.FsCap).TextColor(a.tk.Tx2)
			}
			ui.Text(c, "↑ ↓ 选择 · 回车 / Tab 接受 · Esc 取消").Padding(2, 6).FontSize(theme.FsMicro).TextColor(a.tk.Tx3)
		})
	})
}
