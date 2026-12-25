package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
	"gode/internal/kit"
	"gode/internal/theme"
)

const (
	mdSegSlack    = 10 // 正文与下一块之间的留白
	mdSegMin      = 30 // 正文段最小高度(空段也要能点进去输入)
	mdCellH       = 32 // 表格一行的高度
	mdTableToolsW = 26 // 行尾菜单与复制按钮共用的宽度
)

// mdPend 是表格上排队等执行的结构修改(增删行列、对齐):不在渲染中途改表格,下一次构建开头统一执行。
type mdPend struct {
	seg *mdSeg
	fn  func()
}

// mdQueue 排一个对表格结构的修改,并请求下一帧。
func (a *App) mdQueue(md *mdState, s *mdSeg, op string, fn func()) {
	md.pend = append(md.pend, mdPend{seg: s, fn: func() {
		uxLog.Info("编辑 Markdown 表格", "操作", op)
		fn()
	}})
	a.frameSoon()
}

// mdRunPend 执行排队的修改并写回缓冲区。
func (a *App) mdRunPend(tb *ideTab, md *mdState) {
	if len(md.pend) == 0 {
		return
	}
	todo := md.pend
	md.pend = nil
	if !md.canEdit(tb) {
		return
	}
	md.cell = nil
	touched := map[*mdSeg]bool{}
	for _, p := range todo {
		p.fn()
		touched[p.seg] = true
	}
	for _, s := range md.segs {
		if touched[s] {
			if mdGridOverBudget(md.segs) {
				s.tbl = parseMdTable(mdLinesKeep(s.raw))
				md.cell = nil
				a.toast = "表格太大，请切到源码继续编辑"
				continue
			}
			before := md.ver
			a.mdWriteSegs(tb, md, s)
			if md.ver != before {
				md.undoBlock, md.undoVersion = s, md.ver
			}
			if md.cell != nil && md.cell.seg == s {
				md.cell.raw = s.raw
			}
		}
	}
}

// 表格按范围编辑，正文按段拼合，s 为 nil 时只拼接。
func (a *App) mdWriteSegs(tb *ideTab, md *mdState, s *mdSeg) {
	if !md.canEdit(tb) {
		return
	}
	if s != nil {
		switch {
		case s.table:
			if s.tbl != nil && s.tbl.edited {
				a.mdEditBlock(tb, md, s, editor.Edit{End: len(s.raw), Text: s.tbl.markdown()})
				s.tbl.edited = false
			}
			return
		case s.doc != nil:
			merged := strings.TrimRight(mdPreserveBody(s.raw, s.split, mdEditedSource(s.doc.Text())), "\n")
			if merged != s.raw {
				s.raw, s.split, s.dirty = merged, mdSplitBodyBlocks(merged), true
			}
		}
	}
	out := md.front + md.segsText()
	if md.reader == nil && out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	if out == tb.buf.String() {
		return
	}
	tb.buf.Set(out)
	md.ver = tb.buf.Version()
	md.edited = true
	uxLog.Debug("Markdown 分段写回", "path", tb.path, "段数", len(md.segs))
}

// 普通分段与需要整篇解析的文档共用同一套正文、表格和围栏编辑器。
func (a *App) mdSegsView(c *ui.Context, tb *ideTab, md *mdState, gutter float32) {
	a.mdRunPend(tb, md)
	kit.VScroll(c).Key("mdsegs-" + tb.id).Grow(1).MinHeight(0).Children(func() {
		mdPage(c, gutter).Children(func() {
			if md.reader != nil {
				a.mdDoc(c, tb, md)
				return
			}
			target, top := md.revealSegment(tb)
			for i, s := range md.segs {
				if s == target {
					ui.Box(c.Key("md-section-marker")).Height(0).Shrink(0).Children(func() {
						ui.Box(c).Absolute().Top(top).Size(1, 1).IgnoreInput(true).ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
					})
				}
				a.mdSegment(c, tb, md, i)
			}
		})
	})
}

func (a *App) mdSegment(c *ui.Context, tb *ideTab, md *mdState, i int) {
	s := md.segs[i]
	switch {
	case s.native != "":
		a.mdNativeSection(c.Key("md-block-"+tb.id+"-"+itoa(i)), tb, md, s)
	case s.table:
		if md.largeTable {
			ui.Text(c, "表格较大，按原文分段显示").FontSize(theme.FsCap).TextColor(a.tk.Tx3)
			a.previewTableText(c.Key("md-raw-"+tb.id+"-"+itoa(i)), s.raw, true)
		} else if !md.canEdit(tb) {
			markdown.View(c.Key("md-table-"+tb.id+"-"+itoa(i)), s.raw, a.mdDocumentOptionsAt(tb, md, len(md.front)+s.offset))
		} else {
			a.mdTableView(c, tb, md, i, s)
		}
	case s.doc != nil:
		ed := richtext.EditorBase(c.Key("mdseg-"+tb.id+"-"+itoa(i)), s.doc, richtext.EditorOptions{
			Label:        "Markdown 文档",
			ReadOnly:     !md.canEdit(tb),
			Font:         a.rtFont(),
			Theme:        a.rtTheme(),
			Spans:        a.rtSpans,
			SpansVersion: 1,
			OnLink:       func(dest string) { a.openDocumentLink(tb, dest) },
			OnKey: func(key ui.Key, mods ui.Modifiers) bool {
				return key == ui.KeyV && mods == ui.Cmd && a.mdTryPasteImage(c, tb, md, s)
			},
			NoScrollbar: true,
		}).FillWidth().Height(s.h)
		if ed.Changed() {
			a.mdWriteSegs(tb, md, s)
		}
		a.mdSegFit(s)
	}
}

// mdSegFit 按上一帧量到的段落位置,把正文段编辑器的高度调到刚好放下全部内容(整页统一滚动,编辑器自己不滚)。
// 还没放下(最后一段落没出现)就放大再量,所以第一次显示要几帧收敛。
func (a *App) mdSegFit(s *mdSeg) {
	n := s.doc.Text().ParagraphCount()
	boxes := s.doc.VisibleParagraphs()
	if len(boxes) == 0 {
		return
	}
	last := boxes[len(boxes)-1]
	var want float32
	if last.Index >= n-1 {
		bottom := last.Top + last.Height
		if f := boxes[0]; f.Index == 0 && f.Top < 0 {
			bottom -= f.Top // 编辑器为了露出光标自己滚过一点
		}
		want = bottom + theme.Px(mdSegSlack)
	} else {
		want = s.h*1.5 + 120
	}
	want = max(want, theme.Px(mdSegMin))
	if d := want - s.h; d > .5 || d < -.5 {
		s.h = want
		a.frameSoon()
	}
}

// 单元格按内容分配列宽，过窄时只滚动表格，工具栏始终留在分栏内。
func (a *App) mdTableView(c *ui.Context, tb *ideTab, md *mdState, idx int, s *mdSeg) {
	t := a.tk
	if s.tbl == nil {
		s.tbl = parseMdTable(mdLinesKeep(s.raw))
	}
	switch md.tableDemo {
	case "table-edit":
		md.tableDemo = ""
		md.mdGoCell(s, min(0, len(s.tbl.rows)-1), min(1, s.tbl.cols()-1))
	case "table-pasting":
		md.tableDemo = ""
		md.tablePaste = &mdTablePaste{seg: s}
	case "table-pasted", "table-paste-error":
		data := "POST\t/users\t新建用户\t201\r\nPATCH\t/users/1\t更新用户\t200\r\n"
		if md.tableDemo == "table-paste-error" {
			data = "GET\t/users\nPOST"
		}
		md.tableDemo = ""
		md.mdGoCell(s, len(s.tbl.rows)-1, 0)
		a.mdPasteTable(tb, md, md.cell, data)
	}
	tbl := s.tbl
	weights := mdColWeights(tbl)
	base := "mdt-" + tb.id + "-" + itoa(idx)
	minCol := max(theme.Px(110), a.mdPreviewFontSize()*6)
	minGrid := float32(tbl.cols())*minCol + theme.Px(mdTableToolsW) + 2
	box := ui.Column(c.Key(base)).FillWidth().MinWidth(0).Margin(8, 0, 10, 0).Shrink(0).Gap(6)
	// 横向滚动区内没有可供百分比宽度参考的上限，按外层正文宽度分配各列。
	gridW := max(minGrid, box.LayoutBounds().W)
	box.Children(func() {
		kit.HScroll(c).Key(base + "-scroll").MinWidth(0).Shrink(0).Children(func() {
			ui.Column(c).Width(gridW).Shrink(0).Radius(t.RSm()).Border(1, t.Bd2).Clip().Children(func() {
				for r := -1; r < len(tbl.rows); r++ {
					row := ui.Row(c).MinHeight(a.mdCellHeight()).Shrink(0).AlignItems(ui.Stretch)
					if r < 0 {
						row.Background(t.Fill1)
					} else {
						row.BorderWidth(1, 0, 0, 0).BorderColor(t.Bd1)
					}
					row.Children(func() {
						for col, weight := range weights {
							ui.Row(c.Key(col)).Grow(weight).Basis(0).MinWidth(minCol).AlignItems(ui.Stretch).
								BorderWidth(0, 1, 0, 0).BorderColor(t.Bd1).Children(func() {
								a.mdGridCell(c, tb, md, s, r, col)
								if r < 0 {
									btn := kit.Ib(c, "chevD", kit.IbOpt{Small: true, Tip: "列操作", Color: t.Tx3}).AlignSelf(ui.Center)
									md.tableMenuButton(btn, "table-col", func(m *ui.Menu) { a.mdColumnMenu(m, md, s, r, col) })
								}
							})
						}
						ui.Row(c.Key("tools")).Width(theme.Px(mdTableToolsW)).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
							if r < 0 {
								if kit.Ib(c, "copy", kit.IbOpt{Small: true, Tip: "复制为 Markdown", Color: t.Tx3}).Clicked() {
									a.copyOut(s.raw, "Markdown 表格")
								}
							} else {
								btn := kit.Ib(c, "more", kit.IbOpt{Small: true, Tip: "行操作", Color: t.Tx3})
								md.tableMenuButton(btn, "table-row", func(m *ui.Menu) { a.mdRowMenu(m, md, s, r, 0) })
							}
						})
					})
				}
			})
		})
		ui.Row(c).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
			if kit.Btn(c, "添加行", kit.BtnOpt{Variant: kit.BtnGhost, Small: true, Icon: "plus"}).Clicked() {
				a.mdInsertRow(md, s, len(tbl.rows), 0)
			}
			if kit.Btn(c, "添加列", kit.BtnOpt{Variant: kit.BtnGhost, Small: true, Icon: "plus"}).Clicked() {
				a.mdInsertCol(md, s, -1, tbl.cols())
			}
			a.mdUndoButton(c, tb, md, s, "撤销表格操作")
			if pending := md.tablePaste; pending != nil && pending.seg == s {
				label, action := "正在粘贴表格…", "取消"
				if pending.err != "" {
					label, action = pending.err, "关闭"
				}
				ui.Text(c, label).Grow(1).MinWidth(0).SingleLine().Tooltip(label).FontSize(theme.FsCap).TextColor(t.Tx2)
				if kit.Btn(c, action, kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).Clicked() {
					md.tablePaste = nil
				}
			} else {
				ui.Text(c, "Tab 换格 · Enter 换行 · Esc 取消").Grow(1).MinWidth(0).SingleLine().TextAlign(ui.End).FontSize(theme.FsCap).TextColor(t.Tx3).
					Tooltip("粘贴电子表格中的多列数据时，从当前格向右、向下填写")
			}
		})
	})
}

func (md *mdState) tableMenuButton(btn ui.Element, action string, build func(*ui.Menu)) {
	open := ui.Local(btn, "table-menu", func() bool { return false })
	if md.tableDemo == action {
		md.tableDemo = ""
		*open = true
	}
	kit.MenuBtnOpen(btn, open, build)
}

func (a *App) mdGridCell(c *ui.Context, tb *ideTab, md *mdState, s *mdSeg, r, col int) {
	tbl := s.tbl
	value := tbl.cell(r, col)
	menu := func(m *ui.Menu) {
		a.cellDetailItem(m, tb, *value)
		if menuItem(m, "复制单元格").Disabled(*value == "").Chosen() {
			a.copyOut(*value, "单元格")
		}
		m.Separator()
		a.mdRowMenu(m, md, s, r, col)
		m.Separator()
		a.mdColumnMenu(m, md, s, r, col)
	}
	cell := md.cell
	if cell == nil || cell.seg != s || cell.row != r || cell.col != col {
		a.mdCellView(c, tb, *value, r < 0, tbl.align[col], menu, func() {
			md.mdGoCell(s, r, col)
			a.frameSoon()
		})
		return
	}
	in := ui.TextAreaBase(c.Key("edit"), &cell.value).Grow(1).Basis(0).MinWidth(0).MinHeight(a.mdCellHeight()).
		Lines(1, 5).Padding(theme.Px(5), theme.Px(8)).FontSize(a.mdPreviewFontSize()).LineHeight(1.5).FocusRing(false).
		Label("表格第 " + itoa(r+2) + " 行第 " + itoa(col+1) + " 列").Background(a.tk.Ac.Alpha(.1))
	if r < 0 {
		in.FontWeight(600)
	}
	switch tbl.align[col] {
	case 'c':
		in.TextAlign(ui.Center)
	case 'r':
		in.TextAlign(ui.End)
	}
	in.OnTextKey(func(event ui.TextKey) bool { return a.mdHandleCellKey(tb, md, cell, event) })
	in.OnPaste(func(text string) bool { return a.mdPasteTable(tb, md, cell, text) })
	kit.CtxMenu(in, menu)
	if in.Changed() {
		a.mdWriteCell(tb, md, cell, cell.value)
	}
	if cell.focus {
		cell.focus = false
		in.Focus().ScrollIntoView()
	} else if !in.Focused() {
		md.cell = nil
		a.frameSoon()
	}
}

func (a *App) mdInsertRow(md *mdState, s *mdSeg, r, col int) {
	a.mdQueue(md, s, "插入行", func() {
		s.tbl.insertRow(r)
		md.mdGoCell(s, r, col)
	})
}

func (a *App) mdInsertCol(md *mdState, s *mdSeg, r, col int) {
	a.mdQueue(md, s, "插入列", func() {
		s.tbl.insertCol(col)
		md.mdGoCell(s, r, col)
	})
}

func (a *App) mdRowMenu(m *ui.Menu, md *mdState, s *mdSeg, r, col int) {
	tbl := s.tbl
	if menuItem(m, "在上方插入行").Disabled(r < 0).Chosen() {
		a.mdInsertRow(md, s, r, col)
	}
	if menuItem(m, "在下方插入行").Chosen() {
		a.mdInsertRow(md, s, r+1, col)
	}
	for _, move := range []struct {
		label string
		to    int
	}{{"上移一行", r - 1}, {"下移一行", r + 1}} {
		if menuItem(m, move.label).Disabled(r < 0 || move.to < 0 || move.to >= len(tbl.rows)).Chosen() {
			a.mdQueue(md, s, move.label, func() {
				tbl.moveRow(r, move.to)
				md.mdGoCell(s, move.to, col)
			})
		}
	}
	if menuItem(m, "删除行").Danger().Disabled(r < 0).Chosen() {
		a.mdQueue(md, s, "删除行", func() { tbl.deleteRow(r) })
	}
}

func (a *App) mdColumnMenu(m *ui.Menu, md *mdState, s *mdSeg, r, col int) {
	tbl := s.tbl
	if menuItem(m, "在左侧插入列").Chosen() {
		a.mdInsertCol(md, s, r, col)
	}
	if menuItem(m, "在右侧插入列").Chosen() {
		a.mdInsertCol(md, s, r, col+1)
	}
	for _, move := range []struct {
		label string
		to    int
	}{{"左移一列", col - 1}, {"右移一列", col + 1}} {
		if menuItem(m, move.label).Disabled(move.to < 0 || move.to >= tbl.cols()).Chosen() {
			a.mdQueue(md, s, move.label, func() {
				tbl.moveCol(col, move.to)
				md.mdGoCell(s, r, move.to)
			})
		}
	}
	if menuItem(m, "删除列").Danger().Disabled(tbl.cols() <= 1).Chosen() {
		a.mdQueue(md, s, "删除列", func() { tbl.deleteCol(col) })
	}
	m.Separator()
	cur := tbl.align[col]
	for _, al := range []struct {
		name string
		v    byte
	}{{"本列靠左", 'l'}, {"本列居中", 'c'}, {"本列靠右", 'r'}} {
		if menuItem(m, al.name).Checked(cur == al.v).Chosen() {
			v := al.v
			if cur == v {
				v = 0
			}
			a.mdQueue(md, s, "列对齐", func() { tbl.setAlign(col, v) })
		}
	}
}
