package app

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"gode/internal/demo"
	"gode/internal/kit"
	"gode/internal/term"
	"gode/internal/theme"
)

type termGridCache struct {
	font     ui.Font
	metrics  ui.FontMetrics
	cellW    float32
	glyphs   map[termGridKey]termGridGlyph
	inkProbe *termInkProbe
	inkBatch []termInkRequest
	inkBusy  bool
}

type termGridKey struct {
	text         string
	bold, italic bool
}

type termGridGlyph struct {
	glyphs  []ui.Glyph
	width   float32
	ink     ui.Rect
	needInk bool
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
	a.measureTermGrid(tp)
	if (tp.preview == "reflow" || tp.preview == "commands" || tp.preview == "sticky") && tp.reflowDemo == nil {
		output := demo.TermReflowOutput()
		if tp.preview == "commands" || tp.preview == "sticky" {
			output = termCommandDemoOutput()
		}
		tp.reflowDemo = term.NewPreview(72, 7, output)
	}
	if tp.reflowDemo == nil && tp.scr == nil {
		screen := &term.Screen{Cols: 64}
		segmentText := term.Color{Kind: 2, R: 234, G: 243, B: 255}
		branchColor := term.Color{Kind: 2, R: 49, G: 89, B: 141}
		modelColor := term.Color{Kind: 2, R: 120, G: 70, B: 140}
		for _, sample := range demo.TermGridLines() {
			var line term.Line
			for _, seg := range sample.Segs {
				run := term.Run{Text: seg.Text, Bold: seg.Kind == 'b'}
				switch seg.Kind {
				case 'p':
					run.Fg = term.Color{Kind: 1, Idx: 2}
				case 'u':
					run.Underline = true
				case 's':
					run.Strike = true
				case 'r':
					run.Reverse = true
				case 'c':
					run.Fg = branchColor
				case 'a':
					run.Fg, run.Bg = segmentText, branchColor
				case 'l':
					run.Fg = modelColor
				case 'v':
					run.Fg, run.Bg = segmentText, modelColor
				case 'j':
					run.Fg, run.Bg = modelColor, branchColor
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
			tp.sel = termSel{on: true, a: cellPos{row, 0}, b: cellPos{row, 3}}
		}
	}
	ui.Column(c).Grow(1).MinHeight(0).Clip().Children(func() {
		body := ui.Column(c).Key("termgrid-preview").Grow(1).MinHeight(0).Focusable().Cursor(ui.CursorText)
		tp.bodyR = body.Bounds()
		focused := a.trackTerminalFocus(tp, body)
		if tp.reflowDemo != nil {
			cols := int((tp.bodyR.W - 2*padXTerm) / tp.cellW)
			rows := int((tp.bodyR.H - 2*padYTerm) / termLineH)
			if (cols < 4 || rows < 1) && tp.waits < 8 {
				tp.waits++
				a.frameSoon()
			}
			a.fitTerminal(tp, tp.reflowDemo, cols, rows)
			tp.readTermScreen(tp.reflowDemo)
			if tp.preview == "sticky" && tp.st.MaxY > 0 && !tp.resizing {
				tp.st.Y = min(tp.st.MaxY/2, 25*termLineH)
				tp.preview = "commands"
			}
		} else {
			tp.useTermScreen(tp.scr)
		}
		body.HandleInput(func(ev ui.InputEvent) bool { return a.termInput(c, tp, ev) })
		if tp.preview == "commands" {
			a.termMenu(c, body, tp)
		}
		body.Children(func() {
			tp.over = tp.over[:0]
			a.termViewport(c, tp, func() {
				if tp.reflowDemo != nil {
					a.paintTerminalScreen(c, tp, tp.scr, focused, false)
				} else {
					a.termGrid(c, tp, tp.scr, false, false)
				}
			})
			if tp.reflowDemo != nil {
				a.termReturnToBottom(c, tp)
			}
			if tp.find.open || !tp.find.closingAt.IsZero() {
				a.termFindBar(c, tp)
			}
		})
		kit.Btn(c, "退出预览", kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(func() {
			if tp.rightID != 0 {
				a.endRightTerminal(tp)
				return
			}
			tp.cancelSelection()
			tp.preview, tp.scr, tp.sel = "", nil, termSel{}
			tp.reflowDemo, tp.waits = nil, 0
			tp.find = termFind{}
			tp.st.Y = math.MaxFloat32
			a.redraw()
		})
	})
}

func (a *App) measureTermGrid(tp *termPanel) {
	font := ui.Font{Family: termFamily, Size: termFont, Weight: termBaseWeight, Features: termFontFeats}
	a.termGlyphs.configure(font)
	tp.cellW = a.termGlyphs.cellW
}

func (cache *termGridCache) configure(font ui.Font) {
	if cache.font == font && cache.glyphs != nil {
		return
	}
	cache.font, cache.metrics = font, font.Metrics()
	cache.glyphs = make(map[termGridKey]termGridGlyph)
	cache.inkBatch = nil
	cache.cellW = cache.shape("M", false, false).width
	if cache.cellW < 4 {
		cache.cellW = 6.9
	}
}

func (cache *termGridCache) shape(text string, bold, italic bool) termGridGlyph {
	key := termGridKey{text: text, bold: bold && cache.font.Weight != 700, italic: italic}
	glyph, found := cache.glyphs[key]
	if !found {
		font := cache.font
		font.Italic = italic
		if bold {
			font.Weight = 700
		}
		glyph.glyphs = ui.Shape(text, font)
		for _, item := range glyph.glyphs {
			glyph.width = max(glyph.width, item.X+item.Advance)
		}
		if len(text) > 128 {
			return glyph
		}
		if len(cache.glyphs) >= 2048 {
			clear(cache.glyphs)
		}
		glyph.needInk = len(glyph.glyphs) > 0 && termPrivateIcon(text)
	}
	queue := glyph.needInk && !cache.inkBusy && len(cache.inkBatch) < termInkBatchSize
	if !found || queue {
		key.text = strings.Clone(text)
		if queue {
			cache.inkBatch = append(cache.inkBatch, termInkRequest{key: key, glyphs: glyph.glyphs})
			glyph.needInk = false
		}
		cache.glyphs[key] = glyph
	}
	return glyph
}

func (cache *termGridCache) baseline(bounds ui.Rect, pixelScale float32) float32 {
	offset := (bounds.H + cache.metrics.Ascent - cache.metrics.Descent) / 2
	return termSnap(bounds.Y+min(max(offset, 0), bounds.H), pixelScale)
}

func termSnap(value, scale float32) float32 {
	return float32(math.Round(float64(value*scale))) / scale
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
	cache := &a.termGlyphs
	ui.Box(c).Height(float32(screen.LineCount()) * height).Shrink(0).Draw(func(painter *ui.Painter, bounds ui.Rect) {
		visible := painter.Visible()
		first := max(0, int(math.Floor(float64((visible.Y-bounds.Y)/height))))
		last := min(screen.LineCount(), int(math.Ceil(float64((visible.Y+visible.H-bounds.Y)/height))))
		cols := min(screen.Cols, max(0, int(bounds.W/cellWidth)))
		var blocks []term.CmdBlock
		if source := tp.commandSource(); source != nil {
			blocks = source.CommandBlocksIn(screen.LineBase+first, screen.LineBase+last)
		}
		var matches []termGridMatch
		for row := first; row < last; row++ {
			top, bottom := bounds.Y+float32(row)*height, bounds.Y+float32(row+1)*height
			rowBounds := ui.Rect{X: bounds.X, Y: top, W: bounds.W, H: bottom - top}
			cells := termGridCells{bounds: rowBounds, cols: cols, width: cellWidth}
			deco := a.termRowDeco(tp, row, screen.Cols, blocks)
			var rowMatches []termGridMatch
			if len(deco.hits) > 0 {
				if matches == nil {
					matches = make([]termGridMatch, cols)
				}
				termGridMatches(matches, deco.hits)
				rowMatches = matches
			}
			line := screen.LineAt(row)
			paintTermGridRow(painter, cache, colors, tints, line, deco, cells, rowMatches)
			column := screen.CursorX
			if !showCursor || row != screen.CursorY || column < 0 || column >= cols {
				continue
			}
			if tp.preedit != "" {
				paintTermPreedit(painter, cache, colors, cells.rect(column, cols), tp.preedit)
				continue
			}
			start, end := column, column+1
			if cursorStyle != 1 {
				start, end = termGridCursorSpan(line, column)
			}
			caret := cells.rect(start, end)
			switch cursorStyle {
			case 1:
				caret.W, caret.H, caret.Y = 2, height-2, caret.Y+1
			case 2:
				caret.Y, caret.H = caret.Y+height-3, 2
			}
			painter.Fill(caret, cursorColor, 0)
		}
		a.measureTermInk()
	})
}

func termGridCursorSpan(line term.Line, column int) (int, int) {
	start := 0
	for _, run := range line {
		end := start + run.Columns()
		if column < end {
			for _, width := range run.Cells() {
				if column < start+width {
					return start, start + width
				}
				start += width
			}
			break
		}
		start = end
	}
	return column, column + 1
}

func paintTermPreedit(painter *ui.Painter, cache *termGridCache, colors *theme.Tokens, available ui.Rect, text string) {
	glyph := cache.shape(text, false, false)
	if glyph.width <= 0 {
		return
	}
	available.W = min(available.W, glyph.width)
	painter.Fill(available, colors.Raised, 0)
	baseline := cache.baseline(available, painter.Scale())
	painter.Clip(available, 0, func() {
		painter.Glyphs(glyph.glyphs, available.X, baseline, colors.Tx1)
	})
	stroke := 1 / painter.Scale()
	painter.Fill(ui.Rect{X: available.X, Y: min(baseline+stroke, available.Y+available.H-stroke), W: available.W, H: stroke}, colors.Tx1, 0)
}

func paintTermGridRow(painter *ui.Painter, cache *termGridCache, colors *theme.Tokens, tints termGridTints, line term.Line, deco rowDeco, cells termGridCells, matches []termGridMatch) {
	bounds := cells.bounds
	fillCols := func(first, last int, top, height float32, color ui.Color) {
		if rect := cells.rect(first, last); rect.W > 0 && height > 0 && color.A > 0 {
			rect.Y, rect.H = rect.Y+top, height
			painter.Fill(rect, color, 0)
		}
	}
	column, bgStart := 0, 0
	var background ui.Color
	for _, run := range line {
		if next, _ := runBackground(colors, run); next != background {
			fillCols(bgStart, column, 0, bounds.H, background)
			bgStart, background = column, next
		}
		column += run.Columns()
		if column >= cells.cols {
			break
		}
	}
	fillCols(bgStart, column, 0, bounds.H, background)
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
	baseline := cache.baseline(bounds, painter.Scale())
	stroke := 1 / painter.Scale()
	for _, run := range line {
		if column >= cells.cols {
			break
		}
		if run.Conceal {
			column += run.Columns()
			continue
		}
		foreground := runForeground(colors, run)
		var adjusted [6]ui.Color
		for cluster, width := range run.Cells() {
			if column >= cells.cols {
				break
			}
			if width <= 0 {
				continue
			}
			first := column
			column += width
			if cluster == " " && !run.Underline && !run.Strike {
				continue
			}
			cell := cells.rect(first, column)
			ink := foreground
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
					adjusted[idx] = tints.textColor(colors, foreground, bg, selected, style)
				}
				ink = adjusted[idx]
			}
			if column <= cells.cols && cluster != " " && !paintTermGridSymbol(painter, cluster, cell, ink) {
				glyph := cache.shape(cluster, run.Bold, run.Italic)
				paintTermGridGlyph(painter, glyph, cell, baseline, ink, len(cluster) > 1 || run.Italic || column == cells.cols)
			}
			if run.Underline {
				y := min(baseline+stroke, bounds.Y+bounds.H-stroke)
				painter.Fill(ui.Rect{X: cell.X, Y: y, W: cell.W, H: stroke}, ink, 0)
			}
			if run.Strike {
				y := max(bounds.Y, termSnap(baseline-cache.font.Size/3, painter.Scale()))
				painter.Fill(ui.Rect{X: cell.X, Y: y, W: cell.W, H: stroke}, ink, 0)
			}
		}
	}
}

func paintTermGridGlyph(painter *ui.Painter, glyph termGridGlyph, cell ui.Rect, baseline float32, color ui.Color, clip bool) {
	if cell.W <= 0 || len(glyph.glyphs) == 0 {
		return
	}
	x := cell.X + max(0, (cell.W-glyph.width)/2)
	if glyph.ink.W > 0 && glyph.ink.H > 0 {
		fitX, fitY, scale := fitTermGlyphInk(glyph.ink, cell, x, baseline, .5/painter.Scale())
		transform := ui.Scaling(scale, scale).Then(ui.Translation(fitX-x, fitY-baseline))
		painter.Clip(cell, 0, func() {
			painter.Transform(transform, x, baseline, func() {
				painter.Glyphs(glyph.glyphs, x, baseline, color)
			})
		})
		return
	}
	if glyph.width > cell.W+.01 {
		painter.Clip(cell, 0, func() {
			painter.Transform(ui.Scaling(cell.W/glyph.width, 1), cell.X, baseline, func() {
				painter.Glyphs(glyph.glyphs, cell.X, baseline, color)
			})
		})
		return
	}
	if clip {
		painter.Clip(cell, 0, func() { painter.Glyphs(glyph.glyphs, x, baseline, color) })
	} else {
		painter.Glyphs(glyph.glyphs, x, baseline, color)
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
