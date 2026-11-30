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
		screen := t.captureScreen(t.historyTail(AllHistory))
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
		t.cache = t.captureScreen(t.historyTail(history))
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
	if limit != AllHistory {
		first = max(0, len(history)-limit)
	}
	return history[first:], scrollback.Base() + first
}

func (t *Term) renderHistory(history []vt.HistoryRow, base int) []renderedRow {
	if len(history) == 0 {
		return nil
	}
	offset := base - t.renderedBase
	if offset < 0 || offset > len(t.renderedHistory) {
		t.renderedHistory = nil
	} else if offset > 0 {
		clear(t.renderedHistory[:offset])
		t.renderedHistory = t.renderedHistory[offset:]
	}
	t.renderedBase = base
	for index, row := range history {
		wrapped := row.Wrap > 0
		if index >= len(t.renderedHistory) || t.renderedHistory[index].wrap != row.Wrap {
			width := len(row.Cells)
			if wrapped {
				width = row.Wrap
			}
			line := t.line(width, wrapped, func(col int) *uv.Cell { return row.Cells.At(col) })
			rendered := renderedRow{line: line, wrap: row.Wrap}
			if index >= len(t.renderedHistory) {
				t.renderedHistory = append(t.renderedHistory, rendered)
			} else {
				t.renderedHistory[index] = rendered
			}
		}
	}
	return t.renderedHistory[:len(history)]
}

func (t *Term) captureScreen(history []vt.HistoryRow, base int) *Screen {
	em := t.em.Emulator
	cols, rows, top := em.Width(), em.Height(), len(history)
	pos := em.CursorPosition()
	screen := &Screen{
		Lines: make([]Line, top+rows), Cols: cols, Rows: rows, LineBase: base, ScreenTop: top,
		CursorX: pos.X, CursorY: top + pos.Y, CursorHidden: em.CursorHidden(), Alt: em.IsAltScreen(), Ver: t.ver,
		wrapped: make([]bool, top+rows), layout: t.layout,
	}
	for index, row := range t.renderHistory(history, base) {
		screen.Lines[index], screen.wrapped[index] = row.line, row.wrap > 0
	}
	for row := range rows {
		wrap := em.WrapColumn(row)
		width := cols
		if wrap > 0 {
			width = wrap
		}
		screen.Lines[top+row] = t.line(width, wrap > 0, func(col int) *uv.Cell { return em.CellAt(col, row) })
		screen.wrapped[top+row] = wrap > 0
	}
	return screen
}

func (t *Term) frozenSnapshot(history int) *Screen {
	frozen := t.frozen.screen
	if history == AllHistory || history >= frozen.ScreenTop {
		return frozen
	}
	screen := *frozen
	start := screen.ScreenTop - history
	screen.LineBase, screen.ScreenTop = screen.LineBase+start, history
	screen.CursorY -= start
	screen.Lines, screen.wrapped = screen.Lines[start:], screen.wrapped[start:]
	return &screen
}

func (s *Screen) SoftWrapped(row int) bool {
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
