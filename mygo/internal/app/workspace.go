package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

func (a *App) editorPane(c *ui.Context) {
	pane := a.pane(c, false).Key("ws").Grow(1).Basis(0).MinHeight(0)
	if a.tk.Glass() && !a.customWindowBackground() {
		pane.Material(kit.GlassPane(kit.ClaritySidebar, a.tk.Tone().WsTint))
	}
	if width := pane.Bounds().W; width > 0 {
		a.wsW = width
	}
	a.zoneMarkEditor(pane)
	pane.Children(func() {
		a.workspace(c)
		a.flashOverlay(c)
	})
}

func (a *App) editorWidth() float32 {
	if a.rightPanelShown() && a.wsW > 0 {
		if width, _, overlay := a.rightPanelSize(a.wsW); !overlay {
			return a.wsW - width
		}
	}
	return a.wsW
}

func (a *App) wsNarrow() bool {
	width := a.editorWidth()
	return width > 0 && width < 520
}

func (a *App) paneActionState(c *ui.Context, message, action string, onClick func()) {
	ui.Row(c).Padding(6, 10).Gap(8).AlignItems(ui.Center).Children(func() {
		color := a.tk.Tx2
		if action == "重试" {
			color = a.tk.Err
		}
		ui.Text(c, message).TextColor(color).Grow(1).MinWidth(0)
		kit.Btn(c, action, kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(onClick)
	})
}

// flashOverlay 是「开标签唤起工作区」时边框闪一下的描边层(约 0.9 秒:快速亮起、缓慢淡出)。
func (a *App) flashOverlay(c *ui.Context) {
	el := kit.Since(a.flashAt)
	on := !a.flashAt.IsZero() && el < 280*time.Millisecond
	live := !a.flashAt.IsZero() && el < 1100*time.Millisecond
	if live {
		c.Invalidate() // 动画期间持续出帧
	}
	box := ui.Box(c).Key("flash").Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough().
		Border(2, a.tk.Ac).Radius(a.tk.RLg())
	target := float32(0)
	if on {
		target = 1
	}
	dur := kit.DurSlow
	if !on {
		dur = 600 * time.Millisecond
	}
	box.Opacity(box.AnimateWith("fl", target, dur, kit.EaseOut) * 0.9)
}

// workspace 是工作区内容:标签条 + 当前标签的内容 + 底部面板。
func (a *App) workspace(c *ui.Context) {
	if a.bottomPanelMaximized() { // 底部面板最大化:标签条与编辑器让位
		a.bottomPanel(c)
		return
	}
	ui.Row(c.Key("workspace-upper")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c.Key("workspace-editor")).Grow(1).Basis(0).MinWidth(0).MinHeight(0).Clip().Children(func() {
			a.workspaceEditor(c)
		})
		if a.rightPanelShown() {
			a.rightPanel(c)
		}
	})
	// 底部面板始终在树里:收起时高度 260ms ease-io 归零(内容保留到动画结束),展开时从 0 长出来
	a.guard(c, "底部面板", "bottom", guardCard, func() { a.bottomPanel(c) })
}

func (a *App) workspaceEditor(c *ui.Context) {
	if !a.ide.cycling || c.Modifiers()&ui.Ctrl == 0 {
		a.ide.cycling = false
		a.ide.recordFileVisit()
	}
	if a.ide.splitDir == 0 {
		a.etabs(c)
	} else {
		a.etabsSplitBar(c)
	}
	cur := a.ide.cur()
	key := "tab:empty" // 一个标签出错只隔离这个标签的内容,标签条还在,可以切走或关闭
	if cur != nil {
		key = "tab:" + cur.id
	}
	a.guard(c, "编辑区", key, guardCard, func() { a.workspaceBody(c, cur) })
}

// workspaceBody 是工作区里标签条以下、底部面板以上的内容。
func (a *App) workspaceBody(c *ui.Context, cur *ideTab) {
	switch {
	case cur == nil && a.ide.splitDir == 0:
		a.emptyEditor(c, 0)
	case a.ide.splitDir != 0 && !cur.isVirt(): // 拆分后焦点组可能没有标签(cur 为 nil),两个组各自显示空态
		a.wsSplit(c, cur) // 面包屑在各组里自己画
	case cur.isVirt():
		a.virtView(c, cur)
	case cur.viewer != "":
		a.crumbs(c, cur)
		a.viewerTab(c, cur)
	case cur.err != "":
		a.crumbs(c, cur)
		a.errView(c, cur)
	case cur.diff:
		a.diffTab(c, cur)
	default:
		a.crumbs(c, cur)
		if cur.buf != nil && isMarkdownFile(cur.path) && !a.mdSource(cur) {
			a.mdView(c, cur)
		} else {
			a.codeView(c, cur)
		}
	}
}

func (a *App) emptyEditor(c *ui.Context, pane int8) {
	welcome := !a.hasEditorProject()
	var area ui.Element
	if welcome {
		area = kit.ApplyNativeScroll(c, ui.Scroll(c).Key("ws-empty"), nil, false, true)
	} else {
		area = ui.Column(c.Key("empty-editor"))
	}
	area.Grow(1).Basis(0).MinHeight(0).MinWidth(0).AlignSelf(ui.Stretch)
	if area.DoubleClicked() {
		a.newUntitled(pane)
		c.Invalidate()
	}
	if welcome {
		area.Children(func() { a.wsEmpty(c) })
	}
}

// ───────── 标签条 ─────────

type editorStrip struct {
	scroll                ui.ScrollState
	active                string
	width, left, tabWidth float32
}

func (strip *editorStrip) measure(tabs []*ideTab, active string, width float32) float32 {
	var total, left, span float32
	for _, tab := range tabs {
		if tab.id == active {
			left, span = total, tab.tabWidth
		}
		total += tab.tabWidth
	}
	if width > 0 && span > 0 && (active != strip.active || width != strip.width || span != strip.tabWidth || left != strip.left) {
		strip.scroll.X = clampF(strip.scroll.X, max(0, left+min(span, width)-width), left)
		strip.active, strip.width, strip.left, strip.tabWidth = active, width, left, span
	}
	return total
}

func (a *App) etabs(c *ui.Context) { a.etabsPane(c, 0) }

func (a *App) etabsPane(c *ui.Context, pane int8) {
	t := a.tk
	bar := ui.Row(c).Key("etabs-pane-" + itoa(int(pane))).Height(theme.HTab).Shrink(0).AlignItems(ui.Stretch)
	switch t.Scheme.ID {
	case "a":
		bar.Background(t.Chrome).BorderWidth(0, 0, 1, 0).BorderColor(t.Bd2)
	case "b":
		bar.Padding(4, 4, 0, 4).Gap(2)
	default:
		bar.BorderWidth(0, 0, 1, 0).BorderColor(t.Bd1)
	}
	bar.Children(func() {
		d := a.ide
		tabs, active := d.paneTabs(pane), *d.paneActive(pane)
		state := &d.strips[pane]
		var names map[string]string
		if a.prefs.Bool("editor.tabDirectories", false) {
			names = d.tabDirectories()
		}
		// 标签条永远没有滚动条(设计稿 scroll-spec「标签条」):放不下就横向滚动(滚轮 / Shift + 滚轮 / 触控板),
		// 被遮住的一侧边缘渐隐,溢出时工具区多一个「全部标签」菜单;所以这里不接 kit 的滚动条策略。
		holder := ui.Row(c).Key("etabs-holder").Grow(1).MinWidth(0).AlignItems(ui.Stretch)
		var over, fadeL, fadeR bool
		holder.Children(func() {
			strip := ui.ScrollHorizontal(c).Key("etabs-scroll").TrackScroll(&state.scroll).Shrink(1).MinWidth(0).AlignItems(ui.Stretch).Scrollbars(false)
			w := strip.Bounds().W
			total := state.measure(tabs, active, w)
			over = w > 0 && total > w+1
			fadeL = over && state.scroll.X > 1
			fadeR = over && state.scroll.X < total-w-1
			strip.Children(func() {
				ui.Row(c).AlignItems(ui.Stretch).Children(func() {
					for _, tb := range tabs {
						a.etabPane(c, tb, pane, names[tb.path])
					}
				})
			})
			a.etabFades(c, fadeL, fadeR)
			a.etabBlank(c, pane)
		})
		ui.Row(c).Gap(1).PaddingX(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			if over {
				a.etabListBtn(c, pane)
			}
			if d.splitDir != 0 {
				kit.Ib(c, "x", kit.IbOpt{Small: true, Tip: "关闭这个编辑器组(合并拆分)"}).OnClick(func() { a.closePane(pane) })
				return
			}
			kit.Ib(c, "cols", kit.IbOpt{Small: true, Tip: a.shortcutTip("向右拆分", "splitRight")}).OnClick(func() { a.splitEditor(1) })
			kit.Ib(c, "rows", kit.IbOpt{Small: true, Tip: a.shortcutTip("向下拆分", "splitDown")}).OnClick(func() { a.splitEditor(2) })
			kit.MenuBtn(kit.Ib(c, "more", kit.IbOpt{Small: true, Tip: "更多操作"}), a.tabStripMenu)
		})
	})
}

func (a *App) etabBlank(c *ui.Context, pane int8) {
	blank := ui.Box(c.Key("etabs-blank")).Grow(1).Basis(0).MinWidth(0).AlignSelf(ui.Stretch).Tooltip("双击新建未命名文件")
	if blank.DoubleClicked() {
		a.newUntitled(pane)
	}
}

// etabFades 在标签条被遮住的一侧画 22px 渐隐(不吃指针),提示那边还有标签。
func (a *App) etabFades(c *ui.Context, left, right bool) {
	t := a.tk
	bg := t.BG
	if t.Scheme.ID == "a" {
		bg = t.Chrome
	}
	clear := bg.Alpha(0)
	if left {
		ui.Box(c).Key("etab-fade-l").Absolute().Left(0).Top(0).Bottom(0).Width(22).PassThrough().
			LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: bg, At: 0}, {Color: clear, At: 1}}})
	}
	if right {
		ui.Box(c).Key("etab-fade-r").Absolute().Right(0).Top(0).Bottom(0).Width(22).PassThrough().
			LinearGradient(ui.LinearGradient{Angle: 270, Stops: []ui.GradientStop{{Color: bg, At: 0}, {Color: clear, At: 1}}})
	}
}

func (d *ide) tabDirectories() map[string]string {
	first := make(map[string]string)
	dirs := make(map[string]string)
	for _, tabs := range [][]*ideTab{d.tabs, d.tabs2} {
		for _, tab := range tabs {
			if !isFileTab(tab) || tab.diff {
				continue
			}
			name := baseName(tab.path)
			if previous := first[name]; previous != "" && previous != tab.path {
				dirs[previous], dirs[tab.path] = tabListDir(previous), tabListDir(tab.path)
			} else {
				first[name] = tab.path
			}
		}
	}
	return dirs
}

func (a *App) tabPathTooltip(c *ui.Context, tab ui.Element, path string) {
	if path == "" {
		return
	}
	a.wrappedTooltip(c, tab.Description(path), func() string { return path })
}

func (a *App) wrappedTooltip(c *ui.Context, anchor ui.Element, text func() string) {
	ui.TooltipBase(c, anchor, func(tip ui.Element) {
		tokens := a.tk
		width, _ := c.Size()
		inset := theme.Px(8)
		tip.AttachTo(anchor, ui.AnchorBottom, ui.AnchorTop).AttachEdgeMargin(inset).Margin(theme.Px(6), 0, 0, 0).
			MaxWidth(min(theme.Px(480), max(1, width-2*inset))).Padding(theme.Px(4), inset).
			Radius(tokens.RSm()).Background(tokens.Raised).Border(1, tokens.Bd2)
		if a.look.contrast {
			tip.BorderColor(tokens.Tx1)
		} else {
			if tokens.Glass() && !tokens.ReduceTransp {
				tip.Material(kit.GlassPane(kit.ClarityContent, tokens.Raised.Alpha(.84)))
			}
			for _, shadow := range tokens.Shadow1() {
				tip.Shadow(shadow.X, shadow.Y, shadow.Blur, shadow.Spread, shadow.Color)
			}
		}
		tip.Children(func() { ui.Text(c, text()).FontSize(theme.FsCap).LineHeight(theme.LhUI).TextColor(tokens.Tx1) })
	})
}

func (a *App) etabPane(c *ui.Context, tb *ideTab, pane int8, directory string) {
	tb.keepEditedPreview()
	t := a.tk
	d := a.ide
	on := tb.id == *d.paneActive(pane)
	el := ui.ButtonBase(c).Key("etab-" + tb.id).MaxWidth(200).PaddingX(10).Gap(6).AlignItems(ui.Center).Shrink(0).
		TextColor(t.Tx3).Cursor(ui.CursorDefault).Transition(kit.Fade)
	narrowWs := a.wsNarrow() // 窄档(<520):标签收紧到 130,非当前标签只留 70px 标题
	if narrowWs {
		el.PaddingX(8).MaxWidth(130)
	}
	if tb.pinned {
		el.PaddingX(6)
		if !on {
			el.MaxWidth(34)
		}
	}
	if isFileTab(tb) {
		a.tabPathTooltip(c, el, d.fs.Abs(tb.path))
		dragRef(el, tb.path, false)
	} else if tb.pinned && !on {
		el.Tooltip(a.tabTitle(tb))
	}
	if a.ide.splitDir != 0 {
		a.etabDrag(el, tb, pane)
	}
	kit.CtxMenu(el, func(m *ui.Menu) { a.tabMenu(m, tb) })
	// 鼠标中键关闭标签(对标 VS Code / 浏览器)
	a.onMiddleClick(el, tb.id, func() {
		ideLog.Info("中键关闭标签", "tab", tb.id)
		a.closeTabOnPane(tb.id, pane)
	})
	hov := el.Hovered()
	if on || hov {
		el.TextColor(t.Tx1)
	}
	if on && pane != d.paneSel && !hov {
		el.TextColor(t.Tx2).Opacity(.74)
	}
	switch t.Scheme.ID {
	case "a":
		el.BorderWidth(0, 1, 0, 0).BorderColor(t.Bd1)
		if on {
			el.Background(t.BG)
		}
	case "b":
		el.Radius(t.RSm()).Height(theme.Px(24))
		if on {
			el.Background(t.Fill2)
		}
	}
	if w := el.Bounds().W; w > 0 && tb.tabWidth != w {
		tb.tabWidth = w
		a.frameSoon()
	}
	if el.Clicked() {
		*d.paneActive(pane) = tb.id
		d.paneSel = pane
		if tb.path != "" {
			d.sel = tb.path
		}
	}
	if el.DoubleClicked() {
		tb.preview = false
	}
	el.Children(func() {
		if on && t.Scheme.ID == "a" {
			ui.Box(c).Absolute().Left(0).Right(0).Top(0).Height(2).Background(t.Ac)
		}
		if on && t.Scheme.ID == "c" {
			ui.Box(c).Absolute().Left(10).Right(10).Bottom(0).Height(2).Radius(2, 2, 0, 0).Background(t.Ac)
		}
		if tb.isUntitled() {
			kit.Ic(c, "file", kit.S12)
		} else if tb.virt == "" { // 文件 / 差异标签:与文件树一致的类型图标(认识的语言用徽标)
			a.fileIc(c, baseName(tb.path))
		} else {
			kit.Ic(c, a.tabIcon(tb), kit.S12)
		}
		showName := !tb.pinned || on
		if showName {
			nm := ui.Text(c, a.tabTitle(tb)).SingleLine().Shrink(1).MinWidth(0)
			if narrowWs && !on {
				nm.MaxWidth(70)
			}
			if tb.preview {
				nm.Italic()
			}
			if directory != "" && !tb.diff {
				ui.Text(c, directory).FontSize(theme.FsMicro).TextColor(t.Tx3).SingleLine().TruncateMiddle().MaxWidth(68).MinWidth(0)
			}
			if !tb.diff && tb.virt == "" && d.extmodStates[tb.path] == extDeleted {
				nm.TextColor(t.Tx4).Strikethrough()
			}
		}
		if showName && a.isExternalTab(tb) {
			a.externalChip(c, tb)
		}
		// 右侧:未保存圆点,悬停 / 当前标签显示关闭
		slot := ui.Row(c).Size(14, 14).Justify(ui.Center).AlignItems(ui.Center).Radius(t.RXs()).Shrink(0)
		if tb.hasEdits() && !hov {
			slot.Children(func() { ui.Box(c).Size(6, 6).Radius(3).Background(t.Tx3) })
			return
		}
		x := slot.Key("x-" + tb.id)
		if x.Hovered() {
			x.Background(t.Fill2)
		}
		if x.Clicked() {
			a.closeTabOnPane(tb.id, pane)
		}
		x.Children(func() {
			if on || hov {
				kit.Ic(c, "x", kit.S12).TextColor(t.Tx3)
			}
		})
	})
}

func (a *App) closeWsTab(id string) {
	a.ide.closeTab(id)
}
