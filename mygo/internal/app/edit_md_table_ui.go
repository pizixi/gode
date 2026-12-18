package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
	"gode/internal/kit"
	"gode/internal/theme"
)

const (
	mdSegSlack = 10 // 正文与下一块之间的留白
	mdSegMin   = 30 // 正文段最小高度(空段也要能点进去输入)
	mdCellH    = 32 // 表格一行的高度
	mdDelW     = 26 // 表格每行最右的「删除行」列宽
)

// mdPend 是表格上排队等执行的结构修改(增删行列、对齐):不在渲染中途改表格,下一次构建开头统一执行。
type mdPend struct {
	seg *mdSeg
	fn  func()
}

// mdQueue 排一个对表格结构的修改,并请求下一帧。
func (a *App) mdQueue(md *mdState, s *mdSeg, op string, fn func()) {
	md.pend = append(md.pend, mdPend{seg: s, fn: func() {
		uxLog.Info("预览表格编辑", "操作", op)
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
	md.tblEdit, md.tblHad = "", false // 结构变了,旧的编辑键可能指到别的格子;操作要聚焦的格子由它自己再设
	touched := map[*mdSeg]bool{}
	for _, p := range todo {
		p.fn()
		touched[p.seg] = true
	}
	for _, s := range md.segs {
		if touched[s] {
			a.mdWriteSegs(tb, md, s)
		}
	}
}

// mdWriteSegs 把改过的一段写回缓冲区(其余段原样拼回);s 为 nil 时只拼接。
func (a *App) mdWriteSegs(tb *ideTab, md *mdState, s *mdSeg) {
	if !md.canEdit(tb) {
		return
	}
	if s != nil {
		switch {
		case s.table:
			if s.tbl != nil && s.tbl.edited {
				s.raw = s.tbl.markdown()
				s.tbl.edited = false
				s.dirty = true
			}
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
		} else if a.mdTableView(c, tb, md, i, s) {
			a.mdWriteSegs(tb, md, s)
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

// mdTableView 画一张可编辑的表格,返回这一帧里有没有单元格被输入改动。
func (a *App) mdTableView(c *ui.Context, tb *ideTab, md *mdState, idx int, s *mdSeg) bool {
	t := a.tk
	if s.tbl == nil {
		s.tbl = parseMdTable(mdLinesKeep(s.raw))
	}
	tbl := s.tbl
	n := tbl.cols()
	changed := false
	base := "mdt-" + tb.id + "-" + itoa(idx) + "-"
	keyOf := func(r, col int) string { return base + itoa(r+1) + "-" + itoa(col) } // r = -1 是表头
	cellp := func(r, col int) *string {
		switch {
		case r < 0 && col < len(tbl.head):
			return &tbl.head[col]
		case r >= 0 && r < len(tbl.rows) && col < len(tbl.rows[r]):
			return &tbl.rows[r][col]
		}
		return nil
	}
	weights := mdColWeights(tbl)
	ui.Column(c).Key(base+"box").Margin(8, 0, 10, 0).Shrink(0).Gap(6).Children(func() {
		ui.Column(c).Key(base+"grid").Radius(t.RSm()).Border(1, t.Bd2).Clip().Children(func() {
			for r := -1; r < len(tbl.rows); r++ {
				rr := r
				row := ui.Row(c).MinHeight(a.mdCellHeight()).Shrink(0).AlignItems(ui.Stretch)
				if rr < 0 {
					row.Background(t.Fill1)
				} else {
					row.BorderWidth(1, 0, 0, 0).BorderColor(t.Bd1)
				}
				row.Children(func() {
					for col := 0; col < n; col++ {
						cc := col
						p := cellp(rr, cc)
						if p == nil {
							continue
						}
						key := keyOf(rr, cc)
						if md.tblEdit != key { // 渲染态:行内代码胶囊 / 粗体 / 链接,点一下进入编辑(edit_md_cell.go)
							a.mdCellView(c, tb, key, *p, rr < 0, tbl.align[cc], cc == n-1, weights[cc], func() { md.mdGoCell(key); a.frameSoon() })
							continue
						}
						a.mdCellTab(c, md, tbl, rr, cc, keyOf)
						in := ui.TextAreaBase(c.Key(key), p).Grow(weights[cc]).Basis(0).MinWidth(0).MinHeight(a.mdCellHeight()).Lines(1, 5).Padding(theme.Px(5), theme.Px(8)).FontSize(a.mdPreviewFontSize()).LineHeight(1.5).FocusRing(false)
						if rr < 0 {
							in.FontWeight(600)
						}
						switch tbl.align[cc] {
						case 'c':
							in.TextAlign(ui.Center)
						case 'r':
							in.TextAlign(ui.End)
						}
						if cc < n-1 {
							in.BorderWidth(0, 1, 0, 0).BorderColor(t.Bd1)
						}
						if in.Focused() {
							in.Background(t.Ac.Alpha(.1))
							md.tblHad = true
						} else if md.tblHad { // 拿到过焦点又失焦:退回渲染态
							md.tblEdit, md.tblHad = "", false
							a.frameSoon()
						}
						if md.tblFocus == keyOf(rr, cc) {
							md.tblFocus = ""
							in.Focus()
						}
						if in.Changed() {
							changed = true
							tbl.edited = true
						}
						in.OnTextKey(func(event ui.TextKey) bool {
							if event.Key != ui.KeyEnter || event.Mods != 0 {
								return false
							}
							if rr+1 < len(tbl.rows) {
								md.mdGoCell(keyOf(rr+1, cc))
								a.frameSoon()
							} else {
								a.mdQueue(md, s, "回车新增行", func() {
									tbl.insertRow(len(tbl.rows))
									md.mdGoCell(keyOf(len(tbl.rows)-1, cc))
								})
							}
							return true
						})
						kit.CtxMenu(in, func(m *ui.Menu) { a.cellDetailItem(m, tb, *p); a.mdTableMenu(m, md, s, rr, cc) })
					}
					ui.Row(c).Width(theme.Px(mdDelW)).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
						if rr >= 0 {
							kit.Ib(c, "x", kit.IbOpt{Small: true, Tip: "删除这一行", Color: t.Tx4}).OnClick(func() {
								a.mdQueue(md, s, "删除行", func() { tbl.deleteRow(rr) })
							})
						}
					})
				})
			}
		})
		ui.Row(c).Gap(6).Children(func() {
			kit.Btn(c, "添加行", kit.BtnOpt{Variant: kit.BtnGhost, Small: true, Icon: "plus"}).OnClick(func() {
				a.mdQueue(md, s, "添加行", func() { tbl.insertRow(len(tbl.rows)) })
			})
			kit.Btn(c, "添加列", kit.BtnOpt{Variant: kit.BtnGhost, Small: true, Icon: "plus"}).OnClick(func() {
				a.mdQueue(md, s, "添加列", func() { tbl.insertCol(tbl.cols()) })
			})
		})
	})
	return changed
}

// mdTableMenu 是单元格的右键菜单:行、列的增删与列对齐。r = -1 是表头。
func (a *App) mdTableMenu(m *ui.Menu, md *mdState, s *mdSeg, r, col int) {
	tbl := s.tbl
	if menuItem(m, "在上方插入行").Disabled(r < 0).Chosen() {
		a.mdQueue(md, s, "上方插入行", func() { tbl.insertRow(r) })
	}
	if menuItem(m, "在下方插入行").Chosen() {
		a.mdQueue(md, s, "下方插入行", func() { tbl.insertRow(r + 1) })
	}
	if menuItem(m, "删除行").Disabled(r < 0).Chosen() {
		a.mdQueue(md, s, "删除行", func() { tbl.deleteRow(r) })
	}
	m.Separator()
	if menuItem(m, "在左侧插入列").Chosen() {
		a.mdQueue(md, s, "左侧插入列", func() { tbl.insertCol(col) })
	}
	if menuItem(m, "在右侧插入列").Chosen() {
		a.mdQueue(md, s, "右侧插入列", func() { tbl.insertCol(col + 1) })
	}
	if menuItem(m, "删除列").Disabled(tbl.cols() <= 1).Chosen() {
		a.mdQueue(md, s, "删除列", func() { tbl.deleteCol(col) })
	}
	m.Separator()
	cur := byte(0)
	if col >= 0 && col < len(tbl.align) {
		cur = tbl.align[col]
	}
	for _, al := range []struct {
		name string
		v    byte
	}{{"本列靠左", 'l'}, {"本列居中", 'c'}, {"本列靠右", 'r'}} {
		if menuItem(m, al.name).Checked(cur == al.v).Chosen() {
			v := al.v
			if cur == v {
				v = 0 // 再选一次 = 取消对齐
			}
			a.mdQueue(md, s, "列对齐", func() { tbl.setAlign(col, v) })
		}
	}
}
