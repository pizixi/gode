package app

import (
	"math"

	"github.com/charmbracelet/x/ansi"
	"github.com/egoist/mygo/ui"
	"gode/internal/demo"
	"gode/internal/kit"
	"gode/internal/term"
	"gode/internal/theme"
)

type termGridCache map[ui.Span]termGridGlyph

type termGridGlyph struct {
	layout        *ui.TextLayout
	width, height float32
}

func (a *App) termPreviewGrid(c *ui.Context, tp *termPanel) {
	if tp.cellW == 0 {
		width, _ := c.MeasureText(10000, ui.Span{Text: "MMMMMMMMMM", Font: termFamily, Size: termFont})
		tp.cellW = max(4, width/10)
	}
	if tp.scr == nil {
		screen := &term.Screen{Cols: 64}
		for _, sample := range demo.TermGridLines() {
			var line term.Line
			for _, seg := range sample.Segs {
				run := term.Run{Text: seg.Text, Bold: seg.Kind == 'b'}
				if seg.Kind == 'p' {
					run.Fg = term.Color{Kind: 1, Idx: 2}
				}
				line = append(line, run)
			}
			screen.Lines = append(screen.Lines, line)
		}
		screen.CursorY, screen.CursorX = len(screen.Lines)-1, 18
		tp.scr = screen
	}
	ui.Column(c).Grow(1).MinHeight(0).Clip().Children(func() {
		body := ui.Column(c).Key("termgrid-preview").Grow(1).MinHeight(0).Focusable().Cursor(ui.CursorText)
		tp.bodyR = body.Bounds()
		body.HandleInput(func(ev ui.InputEvent) bool { return a.termInput(c, tp, ev) })
		body.Children(func() {
			a.termViewport(c, tp, func() { a.termGrid(c, tp, tp.scr, false, false) })
		})
		kit.Btn(c, "退出预览", kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(func() {
			tp.cancelSelection()
			tp.preview, tp.scr, tp.sel = "", nil, termSel{}
			tp.st.Y = math.MaxFloat32
			a.redraw()
		})
	})
}

func (cache *termGridCache) layout(span ui.Span) termGridGlyph {
	span.Color = ui.Color{}
	if glyph, ok := (*cache)[span]; ok {
		return glyph
	}
	if *cache == nil {
		*cache = make(termGridCache)
	} else if len(*cache) >= 3072 {
		clear(*cache)
	}
	font := ui.Font{Family: span.Font, Size: span.Size, Weight: span.Weight, Italic: span.Italic, Features: span.Features}
	layout := ui.ShapeRichText([]ui.Span{span}, font, 0)
	width, height := layout.Size()
	glyph := termGridGlyph{layout: layout, width: width, height: height}
	(*cache)[span] = glyph
	return glyph
}

func (a *App) termGrid(c *ui.Context, tp *termPanel, screen *term.Screen, focused, exited bool) {
	height, cellWidth := termLineH, tp.cellW
	if height <= 0 || cellWidth <= 0 {
		return
	}
	showCursor := !screen.CursorHidden && !exited
	cursorColor := a.tk.Tx1.Alpha(a.termCursorIdleOpacity())
	if focused {
		cursorColor = a.tk.Tx1.Alpha(.55)
	}
	if showCursor && focused && a.prefs.Bool("term.blink", true) && !a.cursorBlinkOn() {
		cursorColor = cursorColor.Alpha(.12)
	}
	cursorStyle := a.prefs.Int("term.cursor", 0)
	colors := a.tk
	ui.Box(c).Height(float32(len(screen.Lines)) * height).Shrink(0).Draw(func(painter *ui.Painter, bounds ui.Rect) {
		scroll := tp.scrollY()
		first := int(max(0, scroll/height-1))
		last := min(len(screen.Lines), int(math.Ceil(float64((scroll+tp.viewH)/height)))+1)
		for row := first; row < last; row++ {
			rowBounds := ui.Rect{X: bounds.X, Y: bounds.Y + float32(row)*height, W: bounds.W, H: height}
			deco := a.rowDeco(tp, row, screen.Cols)
			paintTermGridRow(painter, &tp.grid, colors, screen.Lines[row], deco, rowBounds, cellWidth)
			if !showCursor || row != screen.CursorY {
				continue
			}
			caret := ui.Rect{X: bounds.X + float32(screen.CursorX)*cellWidth, Y: rowBounds.Y, W: cellWidth, H: height}
			if tp.preedit != "" {
				span := ui.Span{Text: tp.preedit, Font: termFamily, Size: termFont, Underline: true}
				glyph := tp.grid.layout(span)
				painter.Fill(ui.Rect{X: caret.X, Y: caret.Y, W: glyph.width, H: height}, colors.Raised, 0)
				painter.TextLayout(glyph.layout, caret.X, caret.Y+max(0, (height-glyph.height)/2), colors.Tx1)
				continue
			}
			switch cursorStyle {
			case 1:
				caret.W, caret.H, caret.Y = 2, height-2, caret.Y+1
			case 2:
				caret.Y, caret.H = caret.Y+height-3, 2
			}
			painter.Fill(caret, cursorColor, 0)
		}
	})
}

func paintTermGridRow(painter *ui.Painter, cache *termGridCache, colors *theme.Tokens, line term.Line, deco rowDeco, bounds ui.Rect, cellWidth float32) {
	fillCols := func(first, last int, top, height float32, color ui.Color) {
		if first < last {
			painter.Fill(ui.Rect{X: bounds.X + float32(first)*cellWidth, Y: bounds.Y + top, W: float32(last-first) * cellWidth, H: height}, color, 0)
		}
	}
	column := 0
	for _, run := range line {
		end := column + ansi.StringWidth(run.Text)
		if background, ok := runBackground(colors, run); ok {
			fillCols(column, end, 0, bounds.H, background)
		}
		column = end
	}
	fillCols(deco.sel[0], deco.sel[1], 0, bounds.H, colors.Ac.Alpha(.32))
	for _, hit := range deco.hits {
		color := colors.Warn.Alpha(.38)
		if hit.cur {
			color = colors.Ac.Alpha(.62)
		}
		fillCols(hit.c0, hit.c1, 1, bounds.H-2, color)
	}
	fillCols(deco.link[0], deco.link[1], bounds.H-3, 1, colors.Ac)
	if deco.cmd != 0 {
		color := colors.Ok
		if deco.cmd < 0 {
			color = colors.Err
		}
		painter.Fill(ui.Rect{X: bounds.X - 8, Y: bounds.Y + (bounds.H-6)/2, W: 6, H: 6}, color, 3)
	}
	column = 0
	for _, run := range line {
		for remaining := run.Text; remaining != ""; {
			cluster, width := ansi.FirstGraphemeCluster(remaining, ansi.GraphemeWidth)
			remaining = remaining[len(cluster):]
			if width <= 0 {
				continue
			}
			cell := ui.Rect{X: bounds.X + float32(column)*cellWidth, Y: bounds.Y, W: float32(width) * cellWidth, H: bounds.H}
			column += width
			if cluster == " " && !run.Underline && !run.Strike {
				continue
			}
			span := runSpan(colors, run, cluster)
			if !span.Underline && !span.Strikethrough && paintTermGridSymbol(painter, cluster, cell, span.Color) {
				continue
			}
			glyph := cache.layout(span)
			painter.TextLayout(glyph.layout, cell.X+max(0, (cell.W-glyph.width)/2), cell.Y+max(0, (cell.H-glyph.height)/2), span.Color)
		}
	}
}

var terminalBoxStrokes = map[string]string{
	"─": "lr", "│": "ud", "┌": "rd", "┐": "ld", "└": "ru", "┘": "lu",
	"├": "rud", "┤": "lud", "┬": "lrd", "┴": "lru", "┼": "lrud",
}

func paintTermGridSymbol(painter *ui.Painter, cluster string, cell ui.Rect, color ui.Color) bool {
	if strokes, ok := terminalBoxStrokes[cluster]; ok {
		middleX, middleY := cell.X+cell.W/2, cell.Y+cell.H/2
		for _, stroke := range strokes {
			var edge ui.Rect
			switch stroke {
			case 'l':
				edge = ui.Rect{X: cell.X, Y: middleY - .5, W: cell.W/2 + .5, H: 1}
			case 'r':
				edge = ui.Rect{X: middleX - .5, Y: middleY - .5, W: cell.W/2 + .5, H: 1}
			case 'u':
				edge = ui.Rect{X: middleX - .5, Y: cell.Y, W: 1, H: cell.H/2 + .5}
			case 'd':
				edge = ui.Rect{X: middleX - .5, Y: middleY - .5, W: 1, H: cell.H/2 + .5}
			}
			painter.Fill(edge, color, 0)
		}
		return true
	}
	switch cluster {
	case "█":
	case "▀":
		cell.H /= 2
	case "▄":
		cell.H /= 2
		cell.Y += cell.H
	case "▌":
		cell.W /= 2
	case "▐":
		cell.W /= 2
		cell.X += cell.W
	case "░":
		color = color.Alpha(.25)
	case "▒":
		color = color.Alpha(.50)
	case "▓":
		color = color.Alpha(.75)
	default:
		return false
	}
	painter.Fill(cell, color, 0)
	return true
}
