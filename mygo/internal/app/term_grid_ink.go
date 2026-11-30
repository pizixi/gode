package app

import (
	"image"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
)

const (
	termInkBatchSize = 16
	termInkColumns   = 4
	termInkTile      = 64
	termInkScale     = 2
)

type termInkRequest struct {
	key    termGridKey
	glyphs []ui.Glyph
}

type termInkProbe struct {
	frame    *ui.Tester
	requests []termInkRequest
}

func termPrivateIcon(cluster string) bool {
	symbol, size := utf8.DecodeRuneInString(cluster)
	return size == len(cluster) && (symbol >= 0xe000 && symbol <= 0xf8ff ||
		symbol >= 0xf0000 && symbol <= 0xffffd || symbol >= 0x100000 && symbol <= 0x10fffd)
}

func (a *App) measureTermInk() {
	cache := &a.termGlyphs
	if cache.inkBusy || len(cache.inkBatch) == 0 {
		return
	}
	requests, font, probe := cache.inkBatch, cache.font, cache.inkProbe
	cache.inkBatch, cache.inkBusy = nil, true
	a.bg("测量终端图标轮廓", func() func() {
		defer diag.SpanSlow("app", "测量终端图标轮廓", 25*time.Millisecond)()
		if probe == nil {
			probe = &termInkProbe{}
		}
		bounds := probe.measure(requests)
		return func() {
			cache.inkProbe, cache.inkBusy = probe, false
			if cache.font != font {
				return
			}
			for index, req := range requests {
				if glyph, ok := cache.glyphs[req.key]; ok {
					glyph.ink, glyph.needInk = bounds[index], false
					cache.glyphs[req.key] = glyph
				}
			}
		}
	})
}

func termInkSlot(index int) image.Point {
	return image.Pt(index%termInkColumns*termInkTile, index/termInkColumns*termInkTile)
}

func (probe *termInkProbe) measure(requests []termInkRequest) []ui.Rect {
	if probe.frame == nil {
		probe.frame = ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(ui.RGB(0, 0, 0)).Draw(func(painter *ui.Painter, bounds ui.Rect) {
				for index, req := range probe.requests {
					slot := termInkSlot(index)
					tile := ui.Rect{X: bounds.X + float32(slot.X), Y: bounds.Y + float32(slot.Y), W: termInkTile, H: termInkTile}
					painter.Clip(tile, 0, func() {
						painter.Glyphs(req.glyphs, tile.X+termInkTile/2, tile.Y+termInkTile/2, ui.RGB(255, 255, 255))
					})
				}
			})
		}, termInkTile*termInkColumns, termInkTile*(termInkBatchSize/termInkColumns))
		probe.frame.SetScale(termInkScale)
	}
	probe.requests = requests
	probe.frame.Frame()
	probe.requests = nil
	bitmap := probe.frame.Image()
	bounds := make([]ui.Rect, len(requests))
	for index := range requests {
		slot := termInkSlot(index).Mul(termInkScale)
		tile := image.Rect(0, 0, termInkTile*termInkScale, termInkTile*termInkScale).Add(slot)
		minX, minY, maxX, maxY := tile.Max.X, tile.Max.Y, tile.Min.X, tile.Min.Y
		for row := tile.Min.Y; row < tile.Max.Y; row++ {
			offset := bitmap.PixOffset(tile.Min.X, row)
			for col := tile.Min.X; col < tile.Max.X; col++ {
				if bitmap.Pix[offset] != 0 || bitmap.Pix[offset+1] != 0 || bitmap.Pix[offset+2] != 0 {
					minX, minY = min(minX, col), min(minY, row)
					maxX, maxY = max(maxX, col+1), max(maxY, row+1)
				}
				offset += 4
			}
		}
		if minX >= maxX || minY >= maxY || minX == tile.Min.X || minY == tile.Min.Y || maxX == tile.Max.X || maxY == tile.Max.Y {
			continue
		}
		origin := slot.Add(image.Pt(termInkTile*termInkScale/2, termInkTile*termInkScale/2))
		bounds[index] = ui.Rect{
			X: float32(minX-origin.X) / termInkScale, Y: float32(minY-origin.Y) / termInkScale,
			W: float32(maxX-minX) / termInkScale, H: float32(maxY-minY) / termInkScale,
		}
	}
	return bounds
}

func fitTermGlyphInk(ink, cell ui.Rect, penX, baseline, padding float32) (float32, float32, float32) {
	padX, padY := min(padding, cell.W/4), min(padding, cell.H/4)
	scale := min(1, (cell.W-2*padX)/ink.W, (cell.H-2*padY)/ink.H)
	fit := func(start, size, pen, bearing, extent, inset float32) float32 {
		pen += (bearing + extent/2) * (1 - scale)
		lower := start + inset - bearing*scale
		upper := start + size - inset - (bearing+extent)*scale
		return max(lower, min(pen, upper))
	}
	return fit(cell.X, cell.W, penX, ink.X, ink.W, padX), fit(cell.Y, cell.H, baseline, ink.Y, ink.H, padY), scale
}
