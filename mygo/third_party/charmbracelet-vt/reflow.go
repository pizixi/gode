package vt

import uv "github.com/charmbracelet/ultraviolet"

type ResizeMap struct {
	base, limit int
	rows        []int
}

func (m *ResizeMap) Row(absolute int) (int, bool) {
	index := absolute - m.base
	if index < 0 || index >= len(m.rows) || m.rows[index] >= m.limit {
		return 0, false
	}
	return m.base + m.rows[index], true
}

func (s *Screen) reflow(width, height int, pending bool) (*ResizeMap, bool) {
	history := s.scrollback.Rows()
	oldHeight := s.Height()
	last := max(s.cur.Y, min(s.saved.Y, oldHeight-1))
	for row := oldHeight - 1; row > last; row-- {
		if len(trimCells(s.buf.Line(row))) > 0 || s.wrapAt(row) > 0 {
			last = row
			break
		}
	}
	last = min(last, oldHeight-1)
	points := [2]uv.Position{s.cur.Position, s.saved.Position}
	for index := range points {
		points[index].Y = len(history) + min(points[index].Y, last)
	}
	if pending {
		points[0].X = s.Width()
	}
	used := len(history) + last + 1
	source := make([]HistoryRow, used)
	copy(source, history)
	for row := 0; row <= last; row++ {
		source[len(history)+row] = HistoryRow{Cells: trimCells(s.buf.Line(row)), Wrap: s.wrapAt(row)}
	}
	mapping := &ResizeMap{base: s.scrollback.Base(), rows: make([]int, len(history)+oldHeight)}
	flowed := source
	if width != s.Width() {
		flowed, points = reflowRows(source, width, points, mapping.rows)
	} else {
		for index := range source {
			mapping.rows[index] = index
		}
	}
	for index := used; index < len(mapping.rows); index++ {
		mapping.rows[index] = len(flowed) + index - used
	}

	top := min(points[0].Y, max(mapping.rows[len(history)], len(flowed)-height))
	mapping.limit = top + height
	end := min(mapping.limit, len(flowed))
	s.buf = uv.NewRenderBuffer(width, height)
	s.wraps = make([]int, height)
	s.used = make([]int, height)
	for index, row := range flowed[top:end] {
		s.used[index] = copy(s.buf.Line(index), row.Cells)
		s.wraps[index] = row.Wrap
	}
	if end < len(flowed) {
		s.wraps[end-top-1] = 0
	}
	if s.scrollback != nil {
		s.scrollback.reflowed(flowed[:top:top])
	}
	clear(flowed[top:])
	s.scroll = s.buf.Bounds()
	for index, cursor := range []*Cursor{&s.cur, &s.saved} {
		cursor.Position = uv.Pos(min(points[index].X, width-1), min(max(points[index].Y-top, 0), height-1))
	}
	return mapping, points[0].X == width
}

func reflowRows(source []HistoryRow, width int, oldPoints [2]uv.Position, mapping []int) ([]HistoryRow, [2]uv.Position) {
	flow := make([]HistoryRow, 0, len(source))
	var current uv.Line
	var points [2]uv.Position
	flush := func(wrap int) {
		flow = append(flow, HistoryRow{Cells: trimCells(current), Wrap: wrap})
		current = nil
	}
	for index, row := range source {
		limit := row.Wrap
		if limit == 0 {
			limit = len(row.Cells)
		}
		for _, point := range oldPoints {
			if point.Y == index {
				limit = max(limit, point.X)
			}
		}
		if len(current) == 0 && row.Wrap == 0 && limit <= width {
			mapping[index] = len(flow)
			for pointIndex, point := range oldPoints {
				if point.Y == index {
					points[pointIndex] = uv.Pos(point.X, len(flow))
				}
			}
			flow = append(flow, row)
			continue
		}
		mapping[index] = len(flow)
		for col := 0; col < limit; {
			cell := uv.EmptyCell
			if col < len(row.Cells) && !row.Cells[col].IsZero() {
				cell = row.Cells[col]
			}
			span := min(max(1, cell.Width), limit-col)
			if len(current)+span > width && len(current) > 0 {
				flush(len(current))
			}
			if col == 0 {
				mapping[index] = len(flow)
			}
			for pointIndex, point := range oldPoints {
				if point.Y == index && point.X >= col && point.X < col+span {
					points[pointIndex] = uv.Pos(len(current)+point.X-col, len(flow))
				}
			}
			cell.Width = min(span, width)
			current = append(current, cell)
			for repeat := 1; repeat < cell.Width; repeat++ {
				current = append(current, uv.Cell{})
			}
			col += span
		}
		for pointIndex, point := range oldPoints {
			if point.Y == index && point.X == limit {
				points[pointIndex] = uv.Pos(len(current), len(flow))
			}
		}
		if row.Wrap == 0 || index == len(source)-1 {
			flush(0)
		}
	}
	return flow, points
}
