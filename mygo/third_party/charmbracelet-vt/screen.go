package vt

import (
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/exp/ordered"
)

// Screen represents a virtual terminal screen.
type Screen struct {
	// cb is the callbacks struct to use.
	cb *Callbacks
	// The buffer of the screen.
	buf *uv.RenderBuffer
	// The cur of the screen.
	cur, saved Cursor
	// scroll is the scroll region.
	scroll uv.Rectangle
	// scrollback is the scrollback buffer for lines scrolled off the top.
	scrollback *Scrollback
	wraps      []int
	rotate     []uv.Line
	rotateUsed []int
	reference  bool
	used       []int
}

// NewScreen creates a new screen.
func NewScreen(w, h int) *Screen {
	s := Screen{
		buf:        uv.NewRenderBuffer(w, h),
		scrollback: NewScrollback(DefaultScrollbackSize),
	}
	s.scroll = s.buf.Bounds()
	s.used = make([]int, h)
	return &s
}

// Reset resets the screen.
// It clears the screen, sets the cursor to the top left corner, reset the
// cursor styles, and resets the scroll region.
func (s *Screen) Reset() {
	s.buf.Clear()
	clear(s.used)
	clear(s.wraps)
	s.scrollback.endWrap()
	s.cur = Cursor{}
	s.saved = Cursor{}
	s.scroll = s.buf.Bounds()
	s.buf.Touched = nil
}

// Bounds returns the bounds of the screen.
func (s *Screen) Bounds() uv.Rectangle {
	return s.buf.Bounds()
}

// Touched returns touched lines in the screen buffer.
func (s *Screen) Touched() []*uv.LineData {
	return s.buf.Touched
}

// ClearTouched clears the touched state.
func (s *Screen) ClearTouched() {
	s.buf.Touched = nil
}

// CellAt returns the cell at the given x, y position.
func (s *Screen) CellAt(x int, y int) *uv.Cell {
	return s.buf.CellAt(x, y)
}

// SetCell sets the cell at the given x, y position.
func (s *Screen) SetCell(x, y int, c *uv.Cell) {
	s.buf.SetCell(x, y, c)
	if c != nil {
		s.markUsed(y, x+max(c.Width, 1))
	}
}

func (s *Screen) markUsed(row, end int) {
	if row >= 0 && row < len(s.used) {
		s.used[row] = max(s.used[row], end)
	}
}

func (s *Screen) markAllUsed() {
	for row := range s.used {
		s.used[row] = s.buf.Width()
	}
}

func (s *Screen) usedLine(row int) uv.Line {
	line := s.buf.Line(row)
	return line[:min(s.used[row], len(line))]
}

// Height returns the height of the screen.
func (s *Screen) Height() int {
	return s.buf.Height()
}

// Resize resizes the screen.
func (s *Screen) Resize(width int, height int) {
	if s.buf == nil {
		s.buf = uv.NewRenderBuffer(width, height)
	} else {
		s.buf.Resize(width, height)
		s.buf.Touched = nil
	}
	s.used = make([]int, s.buf.Height())
	s.markAllUsed()
	s.scroll = s.buf.Bounds()
}

// Width returns the width of the screen.
func (s *Screen) Width() int {
	return s.buf.Width()
}

// Clear clears the screen with blank cells.
func (s *Screen) Clear() {
	s.ClearArea(s.Bounds())
}

// ClearWithScrollback saves all non-empty lines to scrollback before clearing.
// This is used for operations like ED 2 (erase screen) where content should
// be preserved in history.
func (s *Screen) ClearWithScrollback() {
	if s.scrollback != nil {
		last := s.Height() - 1
		for last >= 0 && len(trimCells(s.usedLine(last))) == 0 && s.wrapAt(last) == 0 {
			last--
		}
		for row := 0; row <= last; row++ {
			s.scrollback.push(s.usedLine(row), s.wrapAt(row))
		}
	}
	s.Clear()
}

func (s *Screen) wrapAt(row int) int {
	if row >= 0 && row < len(s.wraps) {
		return s.wraps[row]
	}
	return 0
}

func (s *Screen) severWrap(row int) {
	if len(s.wraps) == 0 {
		return
	}
	if row == 0 {
		s.scrollback.endWrap()
	} else {
		s.wraps[row-1] = 0
	}
}

func (s *Screen) clearWraps(area uv.Rectangle) {
	if len(s.wraps) == 0 || area.Min.X > 0 || area.Max.X < s.Width() {
		return
	}
	first, last := max(0, area.Min.Y), min(s.Height(), area.Max.Y)
	if first < last {
		s.severWrap(first)
		clear(s.wraps[first:last])
	}
}

// ClearArea clears the given area.
func (s *Screen) ClearArea(area uv.Rectangle) {
	s.FillArea(nil, area)
}

// Fill fills the screen or part of it.
func (s *Screen) Fill(c *uv.Cell) {
	s.FillArea(c, s.Bounds())
}

// FillArea fills the given area with the given cell.
func (s *Screen) FillArea(c *uv.Cell, area uv.Rectangle) {
	if !s.reference && area.Min.X <= 0 && area.Max.X >= s.buf.Width() && (c == nil || c.Width == 1) {
		s.fillLines(c, area)
	} else {
		s.buf.FillArea(c, area)
		if c != nil && !c.Equal(&uv.EmptyCell) {
			end := min(s.Width(), area.Max.X+max(0, c.Width-1))
			for row := max(area.Min.Y, 0); row < min(area.Max.Y, s.buf.Height()); row++ {
				s.markUsed(row, end)
			}
		}
	}
	s.clearWraps(area)
	s.touchArea(area)
}

func (s *Screen) fillLines(cell *uv.Cell, area uv.Rectangle) {
	fill := uv.EmptyCell
	if cell != nil {
		fill = *cell
	}
	used := s.buf.Width()
	if fill.Equal(&uv.EmptyCell) {
		used = 0
	}
	for row := max(area.Min.Y, 0); row < min(area.Max.Y, s.buf.Height()); row++ {
		fillLine(s.buf.Lines[row], fill)
		s.used[row] = used
	}
}

func fillLine(line uv.Line, cell uv.Cell) {
	if len(line) == 0 {
		return
	}
	line[0] = cell
	for filled := 1; filled < len(line); filled *= 2 {
		copy(line[filled:], line[:filled])
	}
}

// setHorizontalMargins sets the horizontal margins.
func (s *Screen) setHorizontalMargins(left, right int) {
	s.scroll.Min.X = left
	s.scroll.Max.X = right
}

// setVerticalMargins sets the vertical margins.
func (s *Screen) setVerticalMargins(top, bottom int) {
	s.scroll.Min.Y = top
	s.scroll.Max.Y = bottom
}

// setCursorX sets the cursor X position. If margins is true, the cursor is
// only set if it is within the scroll margins.
func (s *Screen) setCursorX(x int, margins bool) {
	s.setCursor(x, s.cur.Y, margins)
}

// setCursor sets the cursor position. If margins is true, the cursor is only
// set if it is within the scroll margins. This follows how [ansi.CUP] works.
func (s *Screen) setCursor(x, y int, margins bool) {
	old := s.cur.Position
	if !margins {
		y = ordered.Clamp(y, 0, s.buf.Height()-1)
		x = ordered.Clamp(x, 0, s.buf.Width()-1)
	} else {
		y = ordered.Clamp(s.scroll.Min.Y+y, s.scroll.Min.Y, s.scroll.Max.Y-1)
		x = ordered.Clamp(s.scroll.Min.X+x, s.scroll.Min.X, s.scroll.Max.X-1)
	}
	s.cur.X, s.cur.Y = x, y

	if s.cb.CursorPosition != nil && (old.X != x || old.Y != y) {
		s.cb.CursorPosition(old, uv.Pos(x, y))
	}
}

// moveCursor moves the cursor by the given x and y deltas. If the cursor
// position is inside the scroll region, it is bounded by the scroll region.
// Otherwise, it is bounded by the screen bounds.
// This follows how [ansi.CUU], [ansi.CUD], [ansi.CUF], [ansi.CUB], [ansi.CNL],
// [ansi.CPL].
func (s *Screen) moveCursor(dx, dy int) {
	scroll := s.scroll
	old := s.cur.Position
	if old.X < scroll.Min.X {
		scroll.Min.X = 0
	}
	if old.X >= scroll.Max.X {
		scroll.Max.X = s.buf.Width()
	}

	pt := uv.Pos(s.cur.X+dx, s.cur.Y+dy)

	var x, y int
	if old.In(scroll) {
		y = ordered.Clamp(pt.Y, scroll.Min.Y, scroll.Max.Y-1)
		x = ordered.Clamp(pt.X, scroll.Min.X, scroll.Max.X-1)
	} else {
		y = ordered.Clamp(pt.Y, 0, s.buf.Height()-1)
		x = ordered.Clamp(pt.X, 0, s.buf.Width()-1)
	}

	s.cur.X, s.cur.Y = x, y

	if s.cb.CursorPosition != nil && (old.X != x || old.Y != y) {
		s.cb.CursorPosition(old, uv.Pos(x, y))
	}
}

// Cursor returns the cursor.
func (s *Screen) Cursor() Cursor {
	return s.cur
}

// CursorPosition returns the cursor position.
func (s *Screen) CursorPosition() (x, y int) {
	return s.cur.X, s.cur.Y
}

// ScrollRegion returns the scroll region.
func (s *Screen) ScrollRegion() uv.Rectangle {
	return s.scroll
}

// SaveCursor saves the cursor.
func (s *Screen) SaveCursor() {
	s.saved = s.cur
}

// RestoreCursor restores the cursor.
func (s *Screen) RestoreCursor() {
	old := s.cur.Position
	s.cur = s.saved

	if s.cb.CursorPosition != nil && (old.X != s.cur.X || old.Y != s.cur.Y) {
		s.cb.CursorPosition(old, s.cur.Position)
	}
}

// setCursorHidden sets the cursor hidden.
func (s *Screen) setCursorHidden(hidden bool) {
	changed := s.cur.Hidden != hidden
	s.cur.Hidden = hidden
	if changed && s.cb.CursorVisibility != nil {
		s.cb.CursorVisibility(!hidden)
	}
}

// setCursorStyle sets the cursor style.
func (s *Screen) setCursorStyle(style CursorStyle, blink bool) {
	changed := s.cur.Style != style || s.cur.Steady != !blink
	s.cur.Style = style
	s.cur.Steady = !blink
	if changed && s.cb.CursorStyle != nil {
		s.cb.CursorStyle(style, !blink)
	}
}

// cursorPen returns the cursor pen.
func (s *Screen) cursorPen() uv.Style {
	return s.cur.Pen
}

// cursorLink returns the cursor link.
func (s *Screen) cursorLink() uv.Link {
	return s.cur.Link
}

// ShowCursor shows the cursor.
func (s *Screen) ShowCursor() {
	s.setCursorHidden(false)
}

// HideCursor hides the cursor.
func (s *Screen) HideCursor() {
	s.setCursorHidden(true)
}

// InsertCell inserts n blank characters at the cursor position pushing out
// cells to the right and out of the screen.
func (s *Screen) InsertCell(n int) {
	if n <= 0 {
		return
	}

	x, y := s.cur.X, s.cur.Y
	s.buf.InsertCellArea(x, y, n, s.blankCell(), s.scroll)
	s.markUsed(y, s.buf.Width())
}

// DeleteCell deletes n cells at the cursor position moving cells to the left.
// This has no effect if the cursor is outside the scroll region.
func (s *Screen) DeleteCell(n int) {
	if n <= 0 {
		return
	}

	x, y := s.cur.X, s.cur.Y
	s.buf.DeleteCellArea(x, y, n, s.blankCell(), s.scroll)
	s.markUsed(y, s.buf.Width())
}

// ScrollUp scrolls the content up n lines within the given region. Lines
// scrolled past the top margin are lost. This is equivalent to [ansi.SU] which
// moves the cursor to the top margin and performs a [ansi.DL] operation.
func (s *Screen) ScrollUp(n int) {
	s.deleteLines(s.scroll.Min.Y, n)
}

// ScrollDown scrolls the content down n lines within the given region. Lines
// scrolled past the bottom margin are lost. This is equivalent to [ansi.SD]
// which moves the cursor to top margin and performs a [ansi.IL] operation.
func (s *Screen) ScrollDown(n int) {
	s.insertLines(s.scroll.Min.Y, n)
}

// InsertLine inserts n blank lines at the cursor position Y coordinate.
// Only operates if cursor is within scroll region. Lines below cursor Y
// are moved down, with those past bottom margin being discarded.
// It returns true if the operation was successful.
func (s *Screen) InsertLine(n int) bool {
	if n <= 0 || !s.cur.In(s.scroll) {
		return false
	}
	s.insertLines(s.cur.Y, n)
	return true
}

func (s *Screen) fullWidth() bool {
	return s.scroll.Min.X == 0 && s.scroll.Max.X == s.buf.Width()
}

func (s *Screen) insertLines(row, count int) {
	end := min(s.Height(), s.scroll.Max.Y)
	if count <= 0 || row < s.scroll.Min.Y || row >= end {
		return
	}
	count = min(count, end-row)
	full := s.fullWidth()
	if s.reference || !full {
		s.buf.InsertLineArea(row, count, s.blankCell(), s.scroll)
		s.markAllUsed()
	} else {
		s.rotateLines(row, end, end-row-count)
		for blank := row; blank < row+count; blank++ {
			s.blankLine(blank)
		}
		s.touchLines(row, end)
	}

	if len(s.wraps) > 0 {
		s.severWrap(row)
		if full {
			copy(s.wraps[row+count:end], s.wraps[row:end-count])
			clear(s.wraps[row : row+count])
			s.wraps[end-1] = 0
		} else {
			clear(s.wraps[row:end])
		}
	}
}

// DeleteLine deletes n lines at the cursor position Y coordinate.
// Only operates if cursor is within scroll region. Lines below cursor Y
// are moved up, with blank lines inserted at the bottom of scroll region.
// If scrollback is enabled and cursor is at the top of the screen, lines
// are saved to the scrollback buffer before deletion.
// It returns true if the operation was successful.
func (s *Screen) DeleteLine(n int) bool {
	if n <= 0 || !s.cur.In(s.scroll) {
		return false
	}
	s.deleteLines(s.cur.Y, n)
	return true
}

func (s *Screen) deleteLines(row, count int) {
	end := min(s.Height(), s.scroll.Max.Y)
	if count <= 0 || row < s.scroll.Min.Y || row >= end {
		return
	}

	count = min(count, end-row)
	full := s.fullWidth()
	save := s.scrollback != nil && row == 0 && full
	if save {
		for removed := row; removed < row+count; removed++ {
			s.scrollback.push(s.usedLine(removed), s.wrapAt(removed))
		}
	}

	if s.reference || !full {
		s.buf.DeleteLineArea(row, count, s.blankCell(), s.scroll)
		s.markAllUsed()
	} else {
		s.rotateLines(row, end, count)
		for blank := end - count; blank < end; blank++ {
			s.blankLine(blank)
		}
		s.touchLines(row, end)
	}

	if len(s.wraps) > 0 {
		if !save {
			s.severWrap(row)
		}
		if full {
			copy(s.wraps[row:end-count], s.wraps[row+count:end])
			clear(s.wraps[end-count : end])
		} else {
			clear(s.wraps[row:end])
		}
	}
}

func (s *Screen) rotateLines(top, bottom, count int) {
	lines := s.buf.Lines[top:bottom]
	if count <= 0 || count >= len(lines) {
		return
	}
	s.rotate = append(s.rotate[:0], lines[:count]...)
	copy(lines, lines[count:])
	copy(lines[len(lines)-count:], s.rotate)
	clear(s.rotate)

	used := s.used[top:bottom]
	s.rotateUsed = append(s.rotateUsed[:0], used[:count]...)
	copy(used, used[count:])
	copy(used[len(used)-count:], s.rotateUsed)
}

func (s *Screen) blankLine(row int) {
	line := s.buf.Lines[row]
	if cell := s.blankCell(); cell != nil {
		fillLine(line, *cell)
		s.used[row] = len(line)
		return
	}
	end := min(s.used[row], len(line))
	for col := range line[:end] {
		line[col] = uv.EmptyCell
	}
	s.used[row] = 0
}

func (s *Screen) touchLines(top, bottom int) {
	buf := s.buf
	width := buf.Width()
	bottom = min(bottom, len(buf.Lines))
	if len(buf.Touched) < bottom {
		buf.Touched = append(buf.Touched, make([]*uv.LineData, bottom-len(buf.Touched))...)
	}
	for row := max(top, 0); row < bottom; row++ {
		touched := buf.Touched[row]
		if touched == nil {
			buf.Touched[row] = &uv.LineData{FirstCell: 0, LastCell: width}
			continue
		}
		touched.FirstCell = min(touched.FirstCell, 0)
		touched.LastCell = max(touched.LastCell, width)
	}
}

// blankCell returns the cursor blank cell with the background color set to the
// current pen background color. If the pen background color is nil, the return
// value is nil.
func (s *Screen) blankCell() *uv.Cell {
	if s.cur.Pen.Bg == nil {
		return nil
	}

	c := uv.EmptyCell
	c.Style.Bg = s.cur.Pen.Bg
	return &c
}

// touchArea marks all lines in the given area as touched.
func (s *Screen) touchArea(area uv.Rectangle) {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		s.buf.TouchLine(area.Min.X, y, area.Max.X-area.Min.X)
	}
}

// Scrollback returns the screen's scrollback buffer.
func (s *Screen) Scrollback() *Scrollback {
	return s.scrollback
}

// SetScrollback sets the screen's scrollback buffer.
// Pass nil to disable scrollback.
func (s *Screen) SetScrollback(sb *Scrollback) {
	s.scrollback = sb
}

// SetScrollbackSize sets the maximum number of lines in the scrollback buffer.
func (s *Screen) SetScrollbackSize(maxLines int) {
	if s.scrollback == nil {
		s.scrollback = NewScrollback(maxLines)
	} else {
		s.scrollback.SetMaxLines(maxLines)
	}
}
