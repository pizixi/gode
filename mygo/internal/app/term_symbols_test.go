package app

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
	"gode/internal/term"
	"gode/internal/theme"
)

func TestTermGridSymbolsJoinAtFractionalDPI(t *testing.T) {
	const cellWidth, rowHeight = 7.6, 20.8
	ink := ui.RGB(37, 95, 171)
	want := color.RGBA{R: ink.R, G: ink.G, B: ink.B, A: 255}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255)).Draw(func(painter *ui.Painter, bounds ui.Rect) {
			for row, line := range []string{"╒══╕", "│██│", "╘══╛"} {
				top, bottom := float32(row)*rowHeight, float32(row+1)*rowHeight
				cells := termGridCells{bounds: ui.Rect{X: bounds.X, Y: bounds.Y + top, W: bounds.W, H: bottom - top}, cols: 4, width: cellWidth}
				for col, symbol := range []rune(line) {
					paintTermGridSymbol(painter, string(symbol), cells.rect(col, col+1), ink)
				}
			}
		})
	}, 36, 64)
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		tester.SetScale(scale)
		tester.Frame()
		img := tester.Image()
		pixel := func(value float32) int { return int(math.Round(float64(value * scale))) }
		rowEnd, colEnd := pixel(rowHeight), pixel(cellWidth)
		centerY, centerX := rowEnd/2, colEnd/2
		lane := max(1, pixel(1))
		for _, point := range []image.Point{
			image.Pt(colEnd-1, centerY-lane), image.Pt(colEnd, centerY-lane),
			image.Pt(colEnd-1, centerY+lane), image.Pt(colEnd, centerY+lane),
			image.Pt(centerX, rowEnd-1), image.Pt(centerX, rowEnd),
			image.Pt(pixel(2*cellWidth)-1, rowEnd+1), image.Pt(pixel(2*cellWidth), rowEnd+1),
		} {
			if got := img.RGBAAt(point.X, point.Y); got != want {
				t.Errorf("倍率 %.2f：格边 %v 应接上相邻线条或色块，得到 %v", scale, point, got)
			}
		}
		if got := img.RGBAAt(colEnd, centerY); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
			t.Errorf("倍率 %.2f：双线之间应保留空隙，得到 %v", scale, got)
		}
	}
}

func TestTermGridPowerlineMeetsANSIBackground(t *testing.T) {
	const cellWidth, rowHeight, scale = 7.6, 20.8, 1.25
	colors := theme.Resolve(theme.Find("paper"), theme.FindScheme("a"), "")
	segment := term.Color{Kind: 2, R: 49, G: 89, B: 141}
	line := term.Line{{Text: "\ue0b6", Fg: segment}, {Text: "  ", Bg: segment}, {Text: "\ue0b4", Fg: segment}}
	var cache termGridCache
	cache.configure(ui.Font{Family: "monospace", Size: 13})
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Width(5 * cellWidth).Height(rowHeight).Background(colors.BG).Draw(func(painter *ui.Painter, bounds ui.Rect) {
			cells := termGridCells{bounds: bounds, cols: 5, width: cellWidth}
			paintTermGridRow(painter, &cache, colors, termHighlightTints(colors), line, rowDeco{}, cells, nil)
		})
	}, 40, 22)
	tester.SetScale(scale)
	tester.Frame()
	img := tester.Image()
	want := color.RGBA{R: segment.R, G: segment.G, B: segment.B, A: 255}
	for _, col := range []int{1, 3} {
		join := int(math.Round(float64(float32(col) * cellWidth * scale)))
		for _, row := range []int{7, 13, 19} {
			if img.RGBAAt(join-1, row) != want || img.RGBAAt(join, row) != want {
				t.Errorf("Powerline 圆角分隔符和底色在 (%d, %d) 没有接上", join, row)
			}
		}
	}
}

func TestTermGridPowerlineDoesNotTriggerWindowsNerdWarning(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("非 Windows 终端仍用字体绘制分隔符")
	}
	panel := &termPanel{scr: &term.Screen{Lines: []term.Line{{{Text: "\ue0b6 main \ue0b4"}}}}}
	if hasPrivateGlyphs(panel) {
		t.Fatal("只包含内置 Powerline 分隔符不应提示安装 Nerd Font")
	}
	panel.scr.Lines[0][0].Text += " \uf15b"
	if !hasPrivateGlyphs(panel) {
		t.Fatal("其他 Nerd Font 图标仍应触发检查")
	}
}

func TestTermGridFitsIconInkWithoutMovingCells(t *testing.T) {
	cell := ui.Rect{X: 10, Y: 20, W: 8, H: 20}
	for _, test := range []struct {
		name       string
		ink        ui.Rect
		scaleX     float32
		scaleY     float32
		wantShiftX bool
	}{
		{"负左边距", ui.Rect{X: -2, Y: -9, W: 7, H: 12}, 1, 1, true},
		{"超宽图标", ui.Rect{X: -1, Y: -9, W: 14, H: 12}, .5, 1, true},
		{"超高图标", ui.Rect{X: 1, Y: -20, W: 5, H: 38}, 1, .5, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			pen, baseline, scaleX, scaleY := fitTermGlyphInk(test.ink, cell, cell.X, 32, .5)
			if scaleX != test.scaleX || scaleY != test.scaleY || (pen != cell.X) != test.wantShiftX {
				t.Fatalf("字形应优先平移，只缩放超出的方向：位置 %v，倍率 %vx%v", pen, scaleX, scaleY)
			}
			left, top := pen+test.ink.X*scaleX, baseline+test.ink.Y*scaleY
			if left < cell.X || left+test.ink.W*scaleX > cell.X+cell.W || top < cell.Y || top+test.ink.H*scaleY > cell.Y+cell.H {
				t.Fatal("字形轮廓超出原字符格")
			}
		})
	}
}
