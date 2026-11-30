package app

import (
	"image"
	"math"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

type termRule uint8

const (
	termLeft termRule = 1 << iota
	termRight
	termUp
	termDown
	termHeavy
	termRound

	termHorizontal = termLeft | termRight
	termVertical   = termUp | termDown
)

var termSolidRules = map[rune]termRule{
	'─': termHorizontal, '│': termVertical,
	'┌': termRight | termDown, '┐': termLeft | termDown, '└': termRight | termUp, '┘': termLeft | termUp,
	'├': termRight | termVertical, '┤': termLeft | termVertical, '┬': termHorizontal | termDown,
	'┴': termHorizontal | termUp, '┼': termHorizontal | termVertical,
	'━': termHeavy | termHorizontal, '┃': termHeavy | termVertical,
	'┏': termHeavy | termRight | termDown, '┓': termHeavy | termLeft | termDown,
	'┗': termHeavy | termRight | termUp, '┛': termHeavy | termLeft | termUp,
	'┣': termHeavy | termRight | termVertical, '┫': termHeavy | termLeft | termVertical,
	'┳': termHeavy | termHorizontal | termDown, '┻': termHeavy | termHorizontal | termUp, '╋': termHeavy | termHorizontal | termVertical,
	'╭': termRound | termRight | termDown, '╮': termRound | termLeft | termDown,
	'╰': termRound | termRight | termUp, '╯': termRound | termLeft | termUp,
	'╴': termLeft, '╵': termUp, '╶': termRight, '╷': termDown,
	'╸': termHeavy | termLeft, '╹': termHeavy | termUp, '╺': termHeavy | termRight, '╻': termHeavy | termDown,
}

var termDoubleRules = map[rune]struct{ single, double termRule }{
	'═': {double: termHorizontal}, '║': {double: termVertical},
	'╔': {double: termRight | termDown}, '╗': {double: termLeft | termDown},
	'╚': {double: termRight | termUp}, '╝': {double: termLeft | termUp},
	'╠': {double: termRight | termVertical}, '╣': {double: termLeft | termVertical},
	'╦': {double: termHorizontal | termDown}, '╩': {double: termHorizontal | termUp}, '╬': {double: termHorizontal | termVertical},
	'╒': {termDown, termRight}, '╓': {termRight, termDown}, '╕': {termDown, termLeft}, '╖': {termLeft, termDown},
	'╘': {termUp, termRight}, '╙': {termRight, termUp}, '╛': {termUp, termLeft}, '╜': {termLeft, termUp},
	'╞': {termVertical, termRight}, '╟': {termRight, termVertical}, '╡': {termVertical, termLeft}, '╢': {termLeft, termVertical},
	'╤': {termDown, termHorizontal}, '╥': {termHorizontal, termDown}, '╧': {termUp, termHorizontal}, '╨': {termHorizontal, termUp},
	'╪': {termVertical, termHorizontal}, '╫': {termHorizontal, termVertical},
}

type termSymbolCanvas struct {
	painter *ui.Painter
	cell    image.Rectangle
	unit    float32
	ink     ui.Color
}

func (canvas termSymbolCanvas) rect(pixels image.Rectangle) ui.Rect {
	return ui.Rect{
		X: float32(pixels.Min.X) * canvas.unit, Y: float32(pixels.Min.Y) * canvas.unit,
		W: float32(pixels.Dx()) * canvas.unit, H: float32(pixels.Dy()) * canvas.unit,
	}
}

func (canvas termSymbolCanvas) fill(pixels image.Rectangle) {
	if clipped := pixels.Intersect(canvas.cell); !clipped.Empty() {
		canvas.painter.Fill(canvas.rect(clipped), canvas.ink, 0)
	}
}

func (canvas termSymbolCanvas) stroke(path *ui.Path, pixels int) {
	canvas.painter.Clip(canvas.rect(canvas.cell), 0, func() {
		canvas.painter.StrokePath(path, float32(pixels)*canvas.unit, canvas.ink)
	})
}

func isTermPowerline(symbol rune) bool {
	return symbol >= '\ue0b0' && symbol <= '\ue0b7'
}

func paintTermGridSymbol(painter *ui.Painter, cluster string, cell ui.Rect, color ui.Color) bool {
	if len(cluster) != 3 {
		return false
	}
	symbol, bytes := utf8.DecodeRuneInString(cluster)
	powerline := isTermPowerline(symbol)
	if bytes != len(cluster) || !powerline && (symbol < '─' || symbol > '▟') {
		return false
	}
	scale := painter.Scale()
	pixel := func(value float32) int { return int(math.Round(float64(value * scale))) }
	pixels := image.Rect(pixel(cell.X), pixel(cell.Y), pixel(cell.X+cell.W), pixel(cell.Y+cell.H))
	if pixels.Empty() {
		return true
	}
	canvas := termSymbolCanvas{painter: painter, cell: pixels, unit: 1 / scale, ink: color}
	center := pixels.Min.Add(image.Pt(pixels.Dx()/2, pixels.Dy()/2))
	light := max(1, pixel(1))
	heavy := max(light+1, pixel(2))
	switch {
	case powerline:
		canvas.powerline(symbol, light)
	case symbol >= '▀':
		canvas.block(symbol, center)
	case symbol >= '┄' && symbol <= '┋':
		index := int(symbol - '┄')
		canvas.dashes(center, 3+index/4, index%4, light, heavy)
	case symbol >= '╌' && symbol <= '╏':
		canvas.dashes(center, 2, int(symbol-'╌'), light, heavy)
	case symbol >= '╱' && symbol <= '╳':
		canvas.diagonals(symbol, light)
	default:
		if rule := termSolidRules[symbol]; rule != 0 {
			switch {
			case rule&termRound != 0:
				canvas.roundCorner(center, rule, light)
			case rule&termHeavy != 0:
				canvas.rules(center, rule, heavy)
			default:
				canvas.rules(center, rule, light)
			}
		} else if rule, ok := termDoubleRules[symbol]; ok {
			canvas.doubleRule(center, rule.single, rule.double, light)
		} else {
			return false
		}
	}
	return true
}

func (canvas termSymbolCanvas) rules(center image.Point, edges termRule, width int) {
	before, after := width/2, (width+1)/2
	left, right := center.X-before, center.X+after
	top, bottom := center.Y-before, center.Y+after
	if edges&termHorizontal != 0 {
		start, end := left, right
		if edges&termLeft != 0 {
			start = canvas.cell.Min.X
		}
		if edges&termRight != 0 {
			end = canvas.cell.Max.X
		}
		canvas.fill(image.Rect(start, top, end, bottom))
		if edges&termUp != 0 {
			canvas.fill(image.Rect(left, canvas.cell.Min.Y, right, top))
		}
		if edges&termDown != 0 {
			canvas.fill(image.Rect(left, bottom, right, canvas.cell.Max.Y))
		}
	} else {
		if edges&termUp != 0 {
			top = canvas.cell.Min.Y
		}
		if edges&termDown != 0 {
			bottom = canvas.cell.Max.Y
		}
		canvas.fill(image.Rect(left, top, right, bottom))
	}
}

func (canvas termSymbolCanvas) doubleRule(center image.Point, single, double termRule, width int) {
	if single == 0 {
		for _, lane := range [...]int{-width, width} {
			offset := image.Pt(lane, lane)
			if double == termLeft|termDown || double == termRight|termUp {
				offset.X = -lane
			}
			canvas.rules(center.Add(offset), double, width)
		}
		return
	}
	before, after := width/2, (width+1)/2
	if double&termHorizontal != 0 {
		canvas.rules(center.Add(image.Pt(0, -width)), double, width)
		canvas.rules(center.Add(image.Pt(0, width)), double, width)
		top, bottom := center.Y-width+after, center.Y+width-before
		if single&termUp != 0 {
			top = canvas.cell.Min.Y
		}
		if single&termDown != 0 {
			bottom = canvas.cell.Max.Y
		}
		canvas.fill(image.Rect(center.X-before, top, center.X+after, bottom))
	} else {
		canvas.rules(center.Add(image.Pt(-width, 0)), double, width)
		canvas.rules(center.Add(image.Pt(width, 0)), double, width)
		left, right := center.X-width+after, center.X+width-before
		if single&termLeft != 0 {
			left = canvas.cell.Min.X
		}
		if single&termRight != 0 {
			right = canvas.cell.Max.X
		}
		canvas.fill(image.Rect(left, center.Y-before, right, center.Y+after))
	}
}

func (canvas termSymbolCanvas) roundCorner(center image.Point, edges termRule, width int) {
	box := canvas.rect(canvas.cell)
	endX, endY := box.X, box.Y
	if edges&termRight != 0 {
		endX += box.W
	}
	if edges&termDown != 0 {
		endY += box.H
	}
	x := (float32(center.X-width/2) + float32(width)/2) * canvas.unit
	y := (float32(center.Y-width/2) + float32(width)/2) * canvas.unit
	var path ui.Path
	path.MoveTo(endX, y)
	path.LineTo((x+endX)/2, y)
	path.QuadTo(x, y, x, (y+endY)/2)
	path.LineTo(x, endY)
	canvas.stroke(&path, width)
}

func (canvas termSymbolCanvas) dashes(center image.Point, count, variant, light, heavy int) {
	width := light
	if variant%2 != 0 {
		width = heavy
	}
	vertical := variant >= 2
	span := canvas.cell.Dx()
	if vertical {
		span = canvas.cell.Dy()
	}
	before, after := width/2, (width+1)/2
	for dash := range count {
		start, end := dash*span/count, (dash+1)*span/count
		if end-start > 1 {
			end--
		}
		if vertical {
			canvas.fill(image.Rect(center.X-before, canvas.cell.Min.Y+start, center.X+after, canvas.cell.Min.Y+end))
		} else {
			canvas.fill(image.Rect(canvas.cell.Min.X+start, center.Y-before, canvas.cell.Min.X+end, center.Y+after))
		}
	}
}

func (canvas termSymbolCanvas) diagonals(symbol rune, width int) {
	box := canvas.rect(canvas.cell)
	var path ui.Path
	if symbol != '╲' {
		path.MoveTo(box.X, box.Y+box.H)
		path.LineTo(box.X+box.W, box.Y)
	}
	if symbol != '╱' {
		path.MoveTo(box.X, box.Y)
		path.LineTo(box.X+box.W, box.Y+box.H)
	}
	canvas.stroke(&path, width)
}

func (canvas termSymbolCanvas) block(symbol rune, center image.Point) {
	box := canvas.cell
	switch {
	case symbol == '▀':
		box.Max.Y = center.Y
	case symbol >= '▁' && symbol <= '█':
		box.Min.Y += min(box.Dy()-1, box.Dy()*int('█'-symbol)/8)
	case symbol >= '▉' && symbol <= '▏':
		box.Max.X = box.Min.X + max(1, box.Dx()*int('▏'-symbol+1)/8)
	case symbol == '▐':
		box.Min.X = center.X
	case symbol >= '░' && symbol <= '▓':
		canvas.ink = canvas.ink.Alpha(float32(symbol-'░'+1) / 4)
	case symbol == '▔':
		box.Max.Y = box.Min.Y + max(1, box.Dy()/8)
	case symbol == '▕':
		box.Min.X = box.Max.X - max(1, box.Dx()/8)
	case symbol >= '▖' && symbol <= '▟':
		quadrants := [...]image.Rectangle{
			{Min: box.Min, Max: center}, image.Rect(center.X, box.Min.Y, box.Max.X, center.Y),
			image.Rect(box.Min.X, center.Y, center.X, box.Max.Y), {Min: center, Max: box.Max},
		}
		mask := [...]uint8{4, 8, 1, 13, 9, 7, 11, 2, 6, 14}[symbol-'▖']
		for quadrant, part := range quadrants {
			if mask&(1<<quadrant) != 0 {
				canvas.fill(part)
			}
		}
		return
	}
	canvas.fill(box)
}

func (canvas termSymbolCanvas) powerline(symbol rune, width int) {
	box := canvas.rect(canvas.cell)
	flat, tip := box.X, box.X+box.W
	if (symbol-'\ue0b0')&2 != 0 {
		flat, tip = tip, flat
	}
	bottom, middle := box.Y+box.H, box.Y+box.H/2
	var path ui.Path
	path.MoveTo(flat, box.Y)
	if symbol < '\ue0b4' {
		path.LineTo(tip, middle)
		path.LineTo(flat, bottom)
	} else {
		const ellipse = .55228475
		controlX, controlY := flat+(tip-flat)*ellipse, box.H/2*ellipse
		path.CubeTo(controlX, box.Y, tip, middle-controlY, tip, middle)
		path.CubeTo(tip, middle+controlY, controlX, bottom, flat, bottom)
	}
	if symbol&1 == 0 {
		path.Close()
		canvas.painter.FillPath(&path, canvas.ink)
	} else {
		canvas.stroke(&path, width)
	}
}
