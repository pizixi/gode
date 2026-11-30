package term

import (
	"io"
	"slices"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
)

const (
	ViewportHistory     = 200
	syncOutputTimeout   = 200 * time.Millisecond
	modeAlternateScroll = ansi.DECMode(1007)
)

type synchronizedFrame struct {
	screen   *Screen
	history  []uv.Line
	lineBase int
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
		screen := t.captureScreen(nil, 0)
		screen.SyncUntil = now.Add(syncOutputTimeout)
		history, base := t.historyTail(max(ViewportHistory, t.viewHistory))
		t.frozen = &synchronizedFrame{screen: screen, history: slices.Clone(history), lineBase: base}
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

// Snapshot 取同一时刻的网格、回看和光标。备用屏幕不带历史，未变化的画面复用结果。
func (t *Term) Snapshot(history int) *Screen {
	return t.snapshotAt(max(history, 0), time.Now())
}

func (t *Term) snapshotAt(history int, now time.Time) *Screen {
	t.screenMu.Lock()
	defer t.screenMu.Unlock()
	t.viewHistory = history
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

func (t *Term) historyTail(limit int) ([]uv.Line, int) {
	em := t.em.Emulator
	if limit <= 0 || em.IsAltScreen() {
		return nil, 0
	}
	history := em.Scrollback().Lines()
	first := max(0, len(history)-limit)
	return history[first:], first
}

func (t *Term) copyHistory(dst []Line, history []uv.Line, cols int) {
	for index, line := range history {
		dst[index] = t.line(cols, func(col int) *uv.Cell {
			if col < len(line) {
				return &line[col]
			}
			return nil
		})
	}
}

func (t *Term) captureScreen(history []uv.Line, base int) *Screen {
	em := t.em.Emulator
	cols, rows, top := em.Width(), em.Height(), len(history)
	pos := em.CursorPosition()
	screen := &Screen{
		Lines: make([]Line, top+rows), Cols: cols, Rows: rows, LineBase: base, ScreenTop: top,
		CursorX: pos.X, CursorY: top + pos.Y, CursorHidden: em.CursorHidden(), Alt: em.IsAltScreen(), Ver: t.ver,
	}
	t.copyHistory(screen.Lines, history, cols)
	for row := range rows {
		screen.Lines[top+row] = t.line(cols, func(col int) *uv.Cell { return em.CellAt(col, row) })
	}
	return screen
}

func (t *Term) frozenSnapshot(history int) *Screen {
	frozen := t.frozen
	count := min(history, len(frozen.history))
	if count == 0 {
		return frozen.screen
	}
	screen := *frozen.screen
	start := len(frozen.history) - count
	screen.LineBase, screen.ScreenTop = frozen.lineBase+start, count
	screen.CursorY += count
	screen.Lines = make([]Line, count+screen.Rows)
	t.copyHistory(screen.Lines, frozen.history[start:], screen.Cols)
	copy(screen.Lines[count:], frozen.screen.Lines)
	return &screen
}
