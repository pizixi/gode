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

type termGridCells struct {
	bounds ui.Rect
	cols   int
	width  float32
}

func (cells termGridCells) rect(first, last int) ui.Rect {
	first, last = min(max(first, 0), cells.cols), min(max(last, 0), cells.cols)
	left := cells.bounds.X + float32(first)*cells.width
	right := cells.bounds.X + float32(last)*cells.width
	return ui.Rect{X: left, Y: cells.bounds.Y, W: max(0, right-left), H: cells.bounds.H}
}

type termGridTints struct {
	selected, match, current ui.Color
}

func termHighlightTints(colors *theme.Tokens) termGridTints {
	if colors.Dark() {
		return termGridTints{colors.Ac.Alpha(.38), colors.Warn.Alpha(.32), colors.Ac.Alpha(.50)}
	}
	return termGridTints{colors.Ac.Alpha(.24), colors.Warn.Alpha(.24), colors.Ac.Alpha(.46)}
}

type termGridMatch uint8

const (
	termNoMatch termGridMatch = iota
	termMatch
	termCurrentMatch
)

func termGridMatches(dst []termGridMatch, hits []rowHit) {
	clear(dst)
	for _, hit := range hits {
		style := termMatch
		if hit.cur {
			style = termCurrentMatch
		}
		for col := max(0, hit.c0); col < min(len(dst), hit.c1); col++ {
			dst[col] = max(dst[col], style)
		}
	}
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
				switch seg.Kind {
				case 'p':
					run.Fg = term.Color{Kind: 1, Idx: 2}
				case 'a':
					run.Fg = term.Color{Kind: 2, R: 234, G: 243, B: 255}
					run.Bg = term.Color{Kind: 2, R: 49, G: 89, B: 141}
				}
				line = append(line, run)
			}
			screen.Lines = append(screen.Lines, line)
		}
		screen.CursorY, screen.CursorX = len(screen.Lines)-1, 18
		tp.scr = screen
		if tp.preview == "highlights" {
			tp.find = termFind{open: true, query: "中文|ABC|é", re: true}
			row := len(screen.Lines) - 2
			tp.sel = termSel{on: true, a: cellPos{row, 5}, b: cellPos{row, 12}}
		}
	}
	ui.Column(c).Grow(1).MinHeight(0).Clip().Children(func() {
		body := ui.Column(c).Key("termgrid-preview").Grow(1).MinHeight(0).Focusable().Cursor(ui.CursorText)
		tp.bodyR = body.Bounds()
		if tp.focusIt {
			body.Focus()
			tp.focusIt = false
		}
		a.termHasFocus = body.Focused()
		body.HandleInput(func(ev ui.InputEvent) bool { return a.termInput(c, tp, ev) })
		body.Children(func() {
			tp.over = tp.over[:0]
			a.termViewport(c, tp, func() { a.termGrid(c, tp, tp.scr, false, false) })
			if tp.find.open || !tp.find.closingAt.IsZero() {
				a.termFindBar(c, tp)
			}
		})
		kit.Btn(c, "退出预览", kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(func() {
			tp.cancelSelection()
			tp.preview, tp.scr, tp.sel = "", nil, termSel{}
			tp.find = termFind{}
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
	tints := termHighlightTints(colors)
	ui.Box(c).Height(float32(len(screen.Lines)) * height).Shrink(0).Draw(func(painter *ui.Painter, bounds ui.Rect) {
		scroll := tp.scrollY()
		first := int(max(0, scroll/height-1))
		last := min(len(screen.Lines), int(math.Ceil(float64((scroll+tp.viewH)/height)))+1)
		cols := min(screen.Cols, max(0, int(bounds.W/cellWidth)))
		var matches []termGridMatch
		for row := first; row < last; row++ {
			rowBounds := ui.Rect{X: bounds.X, Y: bounds.Y + float32(row)*height, W: bounds.W, H: height}
			cells := termGridCells{bounds: rowBounds, cols: cols, width: cellWidth}
			deco := a.rowDeco(tp, row, screen.Cols)
			var rowMatches []termGridMatch
			if len(deco.hits) > 0 {
				if matches == nil {
					matches = make([]termGridMatch, cols)
				}
				termGridMatches(matches, deco.hits)
				rowMatches = matches
			}
			paintTermGridRow(painter, &tp.grid, colors, tints, screen.Lines[row], deco, cells, rowMatches)
			if !showCursor || row != screen.CursorY || screen.CursorX >= cols {
				continue
			}
			caret := cells.rect(screen.CursorX, screen.CursorX+1)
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

func paintTermGridRow(painter *ui.Painter, cache *termGridCache, colors *theme.Tokens, tints termGridTints, line term.Line, deco rowDeco, cells termGridCells, matches []termGridMatch) {
	bounds := cells.bounds
	fillCols := func(first, last int, top, height float32, color ui.Color) {
		if rect := cells.rect(first, last); rect.W > 0 && height > 0 {
			rect.Y, rect.H = rect.Y+top, height
			painter.Fill(rect, color, 0)
		}
	}
	column := 0
	for _, run := range line {
		end := column + ansi.StringWidth(run.Text)
		if background, ok := runBackground(colors, run); ok {
			fillCols(column, end, 0, bounds.H, background)
		}
		column = end
		if column >= cells.cols {
			break
		}
	}
	fillCols(deco.sel[0], deco.sel[1], 0, bounds.H, tints.selected)
	for start := 0; start < len(matches); {
		style := matches[start]
		end := start + 1
		for end < len(matches) && matches[end] == style {
			end++
		}
		switch style {
		case termMatch:
			fillCols(start, end, 1, bounds.H-2, tints.match)
		case termCurrentMatch:
			fillCols(start, end, 1, bounds.H-2, tints.current)
			fillCols(start, end, bounds.H-2, 1, colors.Ac)
		}
		start = end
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
		if column >= cells.cols {
			break
		}
		base := runSpan(colors, run, "")
		var adjusted [6]ui.Color
		for remaining := run.Text; remaining != "" && column < cells.cols; {
			cluster, width := ansi.FirstGraphemeCluster(remaining, ansi.GraphemeWidth)
			remaining = remaining[len(cluster):]
			if width <= 0 {
				continue
			}
			first := column
			column += width
			if cluster == " " && !run.Underline && !run.Strike {
				continue
			}
			cell := cells.rect(first, column)
			span := base
			span.Text = cluster
			style := termNoMatch
			if first < len(matches) {
				style = matches[first]
			}
			selected := deco.sel[0] <= first && first < deco.sel[1]
			if selected || style != termNoMatch {
				idx := int(style)
				if selected {
					idx += 3
				}
				if adjusted[idx].A == 0 {
					bg, ok := runBackground(colors, run)
					if !ok {
						bg = colors.BG
					}
					adjusted[idx] = tints.textColor(colors, span.Color, bg, selected, style)
				}
				span.Color = adjusted[idx]
			}
			if !span.Underline && !span.Strikethrough && paintTermGridSymbol(painter, cluster, cell, span.Color) {
				continue
			}
			glyph := cache.layout(span)
			x, y := cell.X+max(0, (cell.W-glyph.width)/2), cell.Y+max(0, (cell.H-glyph.height)/2)
			if column >= cells.cols && glyph.width > cell.W {
				painter.Clip(cell, 0, func() { painter.TextLayout(glyph.layout, x, y, span.Color) })
			} else {
				painter.TextLayout(glyph.layout, x, y, span.Color)
			}
		}
	}
}

func (tints termGridTints) background(base ui.Color, selected bool, match termGridMatch) ui.Color {
	if selected {
		base = base.Mix(tints.selected, float32(tints.selected.A)/255)
	}
	switch match {
	case termMatch:
		return base.Mix(tints.match, float32(tints.match.A)/255)
	case termCurrentMatch:
		return base.Mix(tints.current, float32(tints.current.A)/255)
	}
	return base
}

func (tints termGridTints) textColor(colors *theme.Tokens, text, base ui.Color, selected bool, match termGridMatch) ui.Color {
	background := tints.background(base, selected, match)
	if gridContrast(background.Mix(text, float32(text.A)/255), background) >= 4.5 {
		return text
	}
	if gridContrast(colors.Tx1, background) >= 4.5 {
		return colors.Tx1
	}
	if black := ui.RGB(0, 0, 0); gridContrast(black, background) >= 4.5 {
		return black
	}
	return ui.RGB(255, 255, 255)
}

var gridLinearRGB = func() [256]float64 {
	var linear [256]float64
	for value := range linear {
		srgb := float64(value) / 255
		if srgb <= .04045 {
			linear[value] = srgb / 12.92
		} else {
			linear[value] = math.Pow((srgb+.055)/1.055, 2.4)
		}
	}
	return linear
}()

func gridContrast(first, second ui.Color) float64 {
	luminance := func(color ui.Color) float64 {
		return .2126*gridLinearRGB[color.R] + .7152*gridLinearRGB[color.G] + .0722*gridLinearRGB[color.B]
	}
	left, right := luminance(first), luminance(second)
	return (max(left, right) + .05) / (min(left, right) + .05)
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
