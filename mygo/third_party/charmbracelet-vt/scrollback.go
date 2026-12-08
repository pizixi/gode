package vt

import (
	"slices"

	uv "github.com/charmbracelet/ultraviolet"
)

// DefaultScrollbackSize is the default maximum number of lines in the scrollback buffer.
const DefaultScrollbackSize = 10000

// Scrollback represents a scrollback buffer that stores lines scrolled off the screen.
type Scrollback struct {
	rows     []HistoryRow
	maxLines int
	base     int
	breaks   int
	cells    int
}

type HistoryRow struct {
	Cells uv.Line
	Wrap  int
}

// NewScrollback creates a new scrollback buffer with the given maximum number of lines.
func NewScrollback(maxLines int) *Scrollback {
	if maxLines <= 0 {
		maxLines = DefaultScrollbackSize
	}
	return &Scrollback{
		rows:     make([]HistoryRow, 0, min(maxLines, 1000)),
		maxLines: maxLines,
	}
}

// Push adds a line to the scrollback buffer.
// If the buffer is full, the oldest line is removed.
func (s *Scrollback) Push(line uv.Line) {
	s.push(line, 0)
}

func (s *Scrollback) push(line uv.Line, wrap int) {
	if s == nil || s.maxLines <= 0 {
		return
	}
	row := HistoryRow{Cells: slices.Clone(trimCells(line)), Wrap: wrap}
	s.rows = append(s.rows, row)
	s.count(row, 1)
	s.trim()
}

func trimCells(line uv.Line) uv.Line {
	for col := len(line) - 1; col >= 0; col-- {
		cell := &line[col]
		if !isBlank(cell) {
			return line[:min(len(line), col+max(1, cell.Width))]
		}
	}
	return nil
}

func isBlank(cell *uv.Cell) bool {
	switch cell.Width {
	case 1:
		if cell.Content != " " {
			return false
		}
	case 0:
		if cell.Content != "" {
			return false
		}
	default:
		return false
	}
	return cell.Style.Fg == nil && cell.Style.Bg == nil && cell.Style.UnderlineColor == nil &&
		cell.Style.Attrs == 0 && cell.Style.Underline == uv.UnderlineNone &&
		cell.Link.URL == "" && cell.Link.Params == ""
}

func (s *Scrollback) count(row HistoryRow, sign int) {
	s.cells += max(row.Wrap, len(row.Cells)) * sign
	if row.Wrap == 0 {
		s.breaks += sign
	}
}

func (s *Scrollback) trim() {
	limit := s.maxLines * 160
	first := 0
	for first < len(s.rows)-1 && (s.breaks > s.maxLines || s.cells > limit) {
		s.count(s.rows[first], -1)
		first++
	}
	clear(s.rows[:first])
	s.rows = s.rows[first:]
	s.base += first
}

func (s *Scrollback) reflowed(rows []HistoryRow) {
	s.rows, s.breaks, s.cells = rows, 0, 0
	for _, row := range rows {
		s.count(row, 1)
	}
}

func (s *Scrollback) endWrap() {
	if s == nil || len(s.rows) == 0 {
		return
	}
	last := &s.rows[len(s.rows)-1]
	if last.Wrap != 0 {
		s.count(*last, -1)
		last.Wrap = 0
		s.count(*last, 1)
	}
}

// PushN adds n lines from the buffer starting at line y to the scrollback.
func (s *Scrollback) PushN(buf *uv.RenderBuffer, y, n int) {
	if s == nil || buf == nil || n <= 0 {
		return
	}

	for i := range min(n, buf.Height()-y) {
		if line := buf.Line(y + i); line != nil {
			s.Push(line)
		}
	}
}

// Len returns the number of lines in the scrollback buffer.
func (s *Scrollback) Len() int {
	if s == nil {
		return 0
	}
	return len(s.rows)
}

func (s *Scrollback) Rows() []HistoryRow {
	if s == nil {
		return nil
	}
	return s.rows
}

func (s *Scrollback) Base() int {
	if s == nil {
		return 0
	}
	return s.base
}

// MaxLines returns the maximum number of lines the scrollback buffer can hold.
func (s *Scrollback) MaxLines() int {
	if s == nil {
		return 0
	}
	return s.maxLines
}

// SetMaxLines sets the maximum number of lines in the scrollback buffer.
// If the current number of lines exceeds the new maximum, oldest lines are removed.
func (s *Scrollback) SetMaxLines(maxLines int) {
	if s == nil || maxLines <= 0 {
		return
	}

	s.maxLines = maxLines
	s.trim()
}

// Line returns the line at the given index.
// Index 0 is the oldest line, Len()-1 is the most recent.
// Returns nil if index is out of bounds.
func (s *Scrollback) Line(index int) uv.Line {
	if s == nil || index < 0 || index >= len(s.rows) {
		return nil
	}
	return s.rows[index].Cells
}

// Lines returns all lines in the scrollback buffer.
// Index 0 is the oldest line.
func (s *Scrollback) Lines() []uv.Line {
	if s == nil {
		return nil
	}
	lines := make([]uv.Line, len(s.rows))
	for index, row := range s.rows {
		lines[index] = row.Cells
	}
	return lines
}

// Clear removes all lines from the scrollback buffer.
func (s *Scrollback) Clear() {
	if s == nil {
		return
	}
	s.base += len(s.rows)
	clear(s.rows)
	s.rows, s.breaks, s.cells = s.rows[:0], 0, 0
}

// CellAt returns the cell at the given position in the scrollback buffer.
// x is the column, y is the line index (0 = oldest).
// Returns nil if position is out of bounds.
func (s *Scrollback) CellAt(x, y int) *uv.Cell {
	line := s.Line(y)
	if line == nil || x < 0 || x >= len(line) {
		return nil
	}
	return &line[x]
}
