package app

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"gode/internal/kit"
	"gode/internal/theme"
)

// Markdown 所见即所得模式下表格单元格的渲染态。
// 没聚焦的单元格按 Markdown 渲染(行内代码胶囊 / 粗体 / 斜体 / 链接,长内容折行、整行变高),
// 点击或 Tab / ⏎ 走到的那一格才是输入框、显示 Markdown 源码;离开后渲染回去。做法对标 Typora / Obsidian 实时预览。
//
// @author ixxxxoooo

// mdCellOptionsFor 返回(并缓存)单元格用的 Markdown 选项：字号与预览正文一致，块间距为 0。
func (a *App) mdCellOptionsFor(tab *ideTab) *markdown.Options {
	base := a.mdOptions() // 先让主题键保持最新
	path := ""
	if tab != nil {
		path = tab.path
	}
	key := a.mdThemeKey + "|cell|" + path
	if a.mdCell == nil || a.mdCellKey != key {
		th := *base.Theme
		th.LineHeight = 1.5
		th.BlockSpacing = 0
		onLink := base.OnLink
		if tab != nil {
			onLink = func(dest string) { a.openDocumentLink(tab, dest) }
		}
		// Options 含 sync.Map,不能整体复制:新建并带上基础选项的回调。
		a.mdCell = &markdown.Options{
			Theme:      &th,
			Extensions: mdExtensions,
			OnLink:     onLink,
			LinkMenu:   base.LinkMenu,
			InlineMath: a.mdInlineMath,
		}
		if tab != nil && a.ide.fs != nil {
			a.mdCell.LoadImage = mdDocumentImages(a.ide.fs, tab.path)
		} else {
			a.mdCell.LoadImage = base.LoadImage
		}
		a.mdCellKey = key
	}
	return a.mdCell
}

// mdCellHeight 让渲染态和输入态共用同一行高，字号放大时不会裁掉文字。
func (a *App) mdCellHeight() float32 {
	line := a.mdPreviewFontSize() * 1.5
	return max(theme.Px(mdCellH), line+theme.Px(10))
}

// mdCellOptions 保留调用方无需文档上下文时的默认入口。
func (a *App) mdCellOptions() *markdown.Options { return a.mdCellOptionsFor(nil) }

// mdCellBlockStart 匹配会被当成块级语法的单元格开头(标题 / 引用 / 列表 / 围栏):单元格里只该有行内语法。
var mdCellBlockStart = regexp.MustCompile("^([#>]|[-+*](\\s|$)|\\d+[.)](\\s|$)|```|~~~)")

// mdCellSource 把单元格源码整理成可渲染的 Markdown:还原转义的竖线,把块级开头转义成普通文字,
// 表头整体加粗，并给行内代码两侧补窄空格，让底色比文字宽出一点。
// 参数 raw 是单元格源码,header 表示是不是表头。返回值是交给 markdown.View 的文本;空单元格返回空串。
func mdCellSource(raw string, header bool) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, `\|`, "|"))
	if s == "" {
		return ""
	}
	if mdCellBlockStart.MatchString(s) {
		s = `\` + s
	}
	if header && !strings.Contains(s, "**") {
		s = "**" + s + "**"
	}
	return padCode(s)
}

// mdCellView 画一个渲染态的单元格:内容是渲染后的 Markdown,上面盖一层透明热区,点一下就进入编辑。
func (a *App) mdCellView(c *ui.Context, tab *ideTab, raw string, header bool, align byte, menu func(*ui.Menu), enter func()) {
	box := ui.Column(c.Key("display")).Grow(1).Basis(0).MinWidth(0).MinHeight(a.mdCellHeight()).Padding(theme.Px(5), theme.Px(8)).Justify(ui.Center)
	if box.Hovered() {
		box.Background(a.tk.Fill1)
	}
	box.Children(func() {
		display := raw
		if len(raw) > previewPartBytes {
			display = clipRunes(raw, 160)
		}
		if src := mdCellSource(display, header); src != "" {
			v := markdown.View(c, src, a.mdCellOptionsFor(tab))
			switch align {
			case 'c':
				v.AlignSelf(ui.Center)
			case 'r':
				v.AlignSelf(ui.End)
			}
		}
		hit := ui.Box(c.Key("cell-hit")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Cursor(ui.CursorText)
		if len(raw) > 64 || box.Truncated() {
			a.tableCellTooltip(c, hit, raw)
		}
		kit.CtxMenu(hit, menu)
		if hit.Clicked() {
			enter()
		}
	})
}

// 保留进入单元格时的原文，取消时连同空白和转义一起复原。
type mdCellEdit struct {
	seg                  *mdSeg
	row, col             int
	value, original, raw string
	focus                bool
}

func (md *mdState) mdGoCell(s *mdSeg, row, col int) {
	if value := s.tbl.cell(row, col); value != nil {
		md.cell = &mdCellEdit{seg: s, row: row, col: col, value: *value, original: *value, raw: s.raw, focus: true}
	}
}

func (a *App) mdWriteCell(tab *ideTab, md *mdState, cell *mdCellEdit, text string) {
	if md.cell != cell || !md.canEdit(tab) {
		return
	}
	s := cell.seg
	value := s.tbl.cell(cell.row, cell.col)
	if value == nil || text == *value {
		return
	}
	// 始终以进入时的边界为准，避免连续输入空格时把上一次的空格误当成列间距。
	edit := s.tbl.cellEdit(cell.raw, cell.row, cell.col, text)
	if text == cell.original {
		edit.Text = cell.raw[edit.Start:edit.End]
	}
	edit.End += len(s.raw) - len(cell.raw)
	if a.mdEditBlock(tab, md, s, edit) {
		*value = mdEscCell(text)
		uxLog.Debug("写入 Markdown 单元格", "行", cell.row, "列", cell.col)
	}
}

// mdCellNeighbor 返回 Tab 方向上的下一个单元格坐标(行 r、列 col;r = -1 是表头);走到头返回 ok=false。
// 参数 rows / cols 是表格的行数(不含表头)与列数,back 为真表示 ⇧Tab(往前)。
func mdCellNeighbor(r, col, rows, cols int, back bool) (nr, nc int, ok bool) {
	if back {
		col--
		if col < 0 {
			r--
			col = cols - 1
		}
		return r, col, r >= -1
	}
	col++
	if col >= cols {
		r++
		col = 0
	}
	return r, col, r < rows
}

// 只在当前输入框处理导航。先写回同帧里刚输入的文字，再切换焦点或追加行。
func (a *App) mdHandleCellKey(tab *ideTab, md *mdState, cell *mdCellEdit, event ui.TextKey) bool {
	if md.cell != cell || !md.canEdit(tab) || event.Mods != 0 && event.Mods != ui.Shift {
		return false
	}
	s := cell.seg
	row, col := cell.row, cell.col
	back := event.Mods == ui.Shift
	switch event.Key {
	case ui.KeyEscape:
		if back {
			return false
		}
		a.mdWriteCell(tab, md, cell, cell.original)
		md.cell = nil
		a.frameSoon()
		return true
	case ui.KeyTab:
		row, col, _ = mdCellNeighbor(row, col, len(s.tbl.rows), s.tbl.cols(), back)
	case ui.KeyEnter:
		if back {
			row--
		} else {
			row++
		}
	default:
		return false
	}
	if row < -1 {
		return event.Key == ui.KeyEnter
	}
	a.mdWriteCell(tab, md, cell, event.Text())
	if row == len(s.tbl.rows) {
		a.mdInsertRow(md, s, row, col)
	} else {
		md.mdGoCell(s, row, col)
		a.frameSoon()
	}
	return true
}

// mdColPad 是每列权重里留给单元格内边距与行内代码胶囊的富余(按字符数计)。
const mdColPad = 6

// mdColWeights 按各列最长内容给列宽分配权重:内容越长的列越宽(内容宽度夹在 [8, 40] 之间,避免一列独占或被压成一条缝),
// 而不是所有列等宽、长说明被挤成一窄条。参数 tbl 是表格;返回值每列一个权重,表头也参与计算。
func mdColWeights(tbl *mdTable) []float32 {
	n := tbl.cols()
	w := make([]float32, n)
	for i := range w {
		w[i] = 8 + mdColPad
	}
	see := func(col int, s string) {
		if col < n {
			w[col] = max(w[col], float32(mdWidthUpTo(s, 40))+mdColPad)
		}
	}
	for col, h := range tbl.head {
		see(col, h)
	}
	for _, r := range tbl.rows {
		for col, cell := range r {
			see(col, cell)
		}
	}
	return w
}
