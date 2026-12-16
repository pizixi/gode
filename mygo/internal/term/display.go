package term

import (
	"io"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
)

const (
	ViewportHistory     = 200
	AllHistory          = -1
	viewHistory         = -2
	syncOutputTimeout   = 200 * time.Millisecond
	modeAlternateScroll = ansi.DECMode(1007)
)

type synchronizedFrame struct {
	screen *Screen
}

type screenLayout struct {
	epoch   uint64
	resizes [4]*vt.ResizeMap
}

type renderedRow struct {
	line Line
	wrap int
}

func NewPreview(cols, rows int, output string) *Term {
	preview := &Term{em: vt.NewSafeEmulator(cols, rows), cols: cols, rows: rows}
	preview.installShellIntegration("")
	stream := oscTitleStream{terminal: preview}
	stream.write([]byte(output))
	return preview
}

func (t *Term) installDisplayModes(onBell func()) {
	t.em.SetCallbacks(vt.Callbacks{
		Title:       t.setTitle,
		Bell:        onBell,
		EnableMode:  func(mode ansi.Mode) { t.setDisplayMode(mode, true) },
		DisableMode: func(mode ansi.Mode) { t.setDisplayMode(mode, false) },
	})
	t.em.RegisterCsiHandler(ansi.Command('?', '$', 'p'), t.reportDisplayMode)
	t.em.RegisterEscHandler('c', func() bool {
		t.frozen, t.alternateScrollOff = nil, false
		return false
	})
}

func (t *Term) setDisplayMode(mode ansi.Mode, enabled bool) {
	switch mode {
	case ansi.ModeSynchronizedOutput:
		if !enabled {
			t.frozen = nil
			return
		}
		now := time.Now()
		if t.frozen != nil && now.Before(t.frozen.screen.SyncUntil) {
			return
		}
		t.ver++
		rows, base := t.historyTail(AllHistory)
		screen := t.captureScreen(rows, base, true)
		screen.SyncUntil = now.Add(syncOutputTimeout)
		t.frozen = &synchronizedFrame{screen: screen}
	case modeAlternateScroll:
		t.alternateScrollOff = !enabled
	default:
		t.onMouseMode(mode, enabled)
	}
}

func (t *Term) reportDisplayMode(params ansi.Params) bool {
	value, _, ok := params.Param(0, 0)
	if !ok {
		return false
	}
	mode := ansi.DECMode(value)
	setting := ansi.ModeReset
	switch mode {
	case ansi.ModeSynchronizedOutput:
		if t.frozen != nil && time.Now().Before(t.frozen.screen.SyncUntil) {
			setting = ansi.ModeSet
		}
	case modeAlternateScroll:
		if !t.alternateScrollOff {
			setting = ansi.ModeSet
		}
	default:
		return false
	}
	_, _ = io.WriteString(t.em.InputPipe(), ansi.ReportMode(mode, setting))
	return true
}

func (t *Term) releaseSynchronizedFrame() {
	t.screenMu.Lock()
	held := t.frozen != nil
	t.frozen = nil
	t.screenMu.Unlock()
	if held {
		t.poke()
	}
}

func (t *Term) ScrollAlternate(lines int) bool {
	t.screenMu.Lock()
	defer t.screenMu.Unlock()
	if lines == 0 || t.alternateScrollOff || t.MouseTracking() || !t.em.Emulator.IsAltScreen() {
		return false
	}
	key := uv.KeyDown
	if lines < 0 {
		key, lines = uv.KeyUp, -lines
	}
	for range min(lines, 16) {
		t.SendKey(key, "", 0)
	}
	return true
}

// Snapshot 取同一时刻的网格、回看和光标。传 AllHistory 取全部保留的历史；备用屏幕无历史。
func (t *Term) Snapshot(history int) *Screen {
	return t.snapshotAt(max(history, AllHistory), time.Now())
}

// ViewSnapshot 在相邻画面间共享只读历史页，保留全部回看和原有全局行号。
func (t *Term) ViewSnapshot() *Screen { return t.snapshotAt(viewHistory, time.Now()) }

func (t *Term) snapshotAt(history int, now time.Time) *Screen {
	t.screenMu.Lock()
	defer t.screenMu.Unlock()
	version := t.ver
	if t.frozen != nil {
		if now.Before(t.frozen.screen.SyncUntil) {
			version = t.frozen.screen.Ver
		} else {
			t.frozen = nil
		}
	}
	if t.cache != nil && t.cache.Ver == version && t.cacheSB == history {
		return t.cache
	}
	if t.frozen != nil {
		t.cache = t.frozenSnapshot(history)
	} else {
		rows, base := t.historyTail(history)
		t.cache = t.captureScreen(rows, base, history == viewHistory)
	}
	t.cacheSB = history
	return t.cache
}

func (t *Term) historyTail(limit int) ([]vt.HistoryRow, int) {
	em := t.em.Emulator
	if em.IsAltScreen() {
		return nil, 0
	}
	scrollback := em.Scrollback()
	history := scrollback.Rows()
	first := 0
	if limit >= 0 {
		first = max(0, len(history)-limit)
	}
	return history[first:], scrollback.Base() + first
}

const historyPageSize = 128

type historyPage [historyPageSize]renderedRow
type historyPages struct {
	base, end int
	pages     []*historyPage
}

func (h historyPages) at(index int) renderedRow {
	return h.pages[index/historyPageSize-h.base/historyPageSize][index%historyPageSize]
}

// 回看只从尾部追加，淘汰时前移绝对行号。重排时丢弃索引，软换行结束可能修改旧末行。
func (t *Term) renderHistory(history []vt.HistoryRow, base int) historyPages {
	if len(history) == 0 {
		if !t.em.Emulator.IsAltScreen() {
			t.renderedHistory = historyPages{}
		}
		return historyPages{}
	}
	old := t.renderedHistory
	end := base + len(history)
	start := base
	if old.base <= base && old.end > base && old.end <= end {
		start = old.end
		if old.at(start-1).wrap != history[start-1-base].Wrap {
			start--
		}
		if start == end && base == old.base {
			return old
		}
	}
	first := base / historyPageSize
	next := historyPages{base: base, end: end, pages: make([]*historyPage, (end-1)/historyPageSize-first+1)}
	if start > base {
		copy(next.pages, old.pages[first-old.base/historyPageSize:])
	}
	for index := start; index < end; index++ {
		page := index/historyPageSize - first
		if index == start || index%historyPageSize == 0 {
			fresh := new(historyPage)
			if prior := next.pages[page]; prior != nil {
				*fresh = *prior
			}
			next.pages[page] = fresh
		}
		row := history[index-base]
		width := len(row.Cells)
		if row.Wrap > 0 {
			width = row.Wrap
		}
		line := t.line(width, row.Wrap > 0, func(col int) *uv.Cell { return row.Cells.At(col) })
		next.pages[page][index%historyPageSize] = renderedRow{line: line, wrap: row.Wrap}
	}
	t.renderedHistory = next
	return next
}

func (t *Term) captureScreen(history []vt.HistoryRow, base int, paged bool) *Screen {
	em := t.em.Emulator
	cols, rows, top := em.Width(), em.Height(), len(history)
	pages := t.renderHistory(history, base)
	start := top
	if paged && top >= historyPageSize {
		start = 0
	}
	pos := em.CursorPosition()
	screen := &Screen{
		Lines: make([]Line, start+rows), Cols: cols, Rows: rows, LineBase: base, ScreenTop: top,
		CursorX: pos.X, CursorY: top + pos.Y, CursorHidden: em.CursorHidden(), Alt: em.IsAltScreen(), Ver: t.ver,
		wrapped: make([]bool, start+rows), layout: t.layout,
	}
	if start < top {
		screen.history = pages
	}
	for index := range start {
		row := pages.at(base + index)
		screen.Lines[index], screen.wrapped[index] = row.line, row.wrap > 0
	}
	for row := range rows {
		wrap := em.WrapColumn(row)
		width := cols
		if wrap > 0 {
			width = wrap
		}
		screen.Lines[start+row] = t.line(width, wrap > 0, func(col int) *uv.Cell { return em.CellAt(col, row) })
		screen.wrapped[start+row] = wrap > 0
	}
	return screen
}

func (t *Term) frozenSnapshot(history int) *Screen {
	frozen := t.frozen.screen
	if history == viewHistory {
		return frozen
	}
	if history == AllHistory || history >= frozen.ScreenTop {
		if frozen.history.pages != nil {
			return frozen.flatten(0)
		}
		return frozen
	}
	screen := *frozen
	start := screen.ScreenTop - history
	if frozen.history.pages != nil {
		return frozen.flatten(start)
	}
	screen.LineBase, screen.ScreenTop = screen.LineBase+start, history
	screen.CursorY -= start
	screen.Lines, screen.wrapped = screen.Lines[start:], screen.wrapped[start:]
	return &screen
}

func (s *Screen) flatten(start int) *Screen {
	flat := *s
	flat.history = historyPages{}
	flat.LineBase += start
	flat.ScreenTop -= start
	flat.CursorY -= start
	flat.Lines = make([]Line, s.LineCount()-start)
	flat.wrapped = make([]bool, len(flat.Lines))
	for i := range flat.Lines {
		flat.Lines[i], flat.wrapped[i] = s.LineAt(i+start), s.SoftWrapped(i+start)
	}
	return &flat
}

func (s *Screen) LineCount() int { return len(s.Lines) + s.history.end - s.history.base }

func (s *Screen) LineAt(row int) Line {
	if s.history.pages != nil {
		if row < s.ScreenTop {
			return s.history.at(s.LineBase + row).line
		}
		row -= s.ScreenTop
	}
	return s.Lines[row]
}

func (s *Screen) SoftWrapped(row int) bool {
	if s.history.pages != nil && row >= 0 {
		if row < s.ScreenTop {
			return s.history.at(s.LineBase+row).wrap > 0
		}
		row -= s.ScreenTop
	}
	return row >= 0 && row < len(s.wrapped) && s.wrapped[row]
}

func (s *Screen) RowFrom(previous *Screen, row int) (int, bool) {
	if previous.Alt || s.Alt || s.layout.epoch-previous.layout.epoch > uint64(len(s.layout.resizes)) {
		return 0, false
	}
	absolute := previous.LineBase + row
	for epoch := previous.layout.epoch; epoch < s.layout.epoch; epoch++ {
		var ok bool
		absolute, ok = s.layout.resizes[epoch%uint64(len(s.layout.resizes))].Row(absolute)
		if !ok {
			return 0, false
		}
	}
	return absolute - s.LineBase, true
}
