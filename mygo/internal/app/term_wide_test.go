package app

import (
	"image/color"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"gode/internal/term"
	"gode/internal/theme"
)

// 含宽字符的行按格子切段:窄字符连续成段,每个宽字符单独一段,列号按「宽字符 2 格」累计。
func TestTermSegmentsWideChars(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a", FakeLights: true})
	ln := term.Line{{Text: "ab你好c"}, {Text: "d", Bold: true}}
	if !lineHasWide(ln) {
		t.Fatal("应识别出宽字符")
	}
	if lineHasWide(term.Line{{Text: "plain ascii ─ box"}}) {
		t.Fatal("制表符等单宽字符不该算宽")
	}
	var got [][2]string
	for _, s := range termSegments(a.tk, ln) {
		got = append(got, [2]string{itoa(s.col), s.span.Text})
	}
	want := [][2]string{{"0", "ab"}, {"2", "你"}, {"4", "好"}, {"6", "c"}, {"7", "d"}}
	if len(got) != len(want) {
		t.Fatalf("分段 %v,想要 %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 段 %v,想要 %v", i, got[i], want[i])
		}
	}
}

func TestTermSegmentsKeepGraphemesTogether(t *testing.T) {
	colors := theme.Resolve(theme.Find("paper"), theme.FindScheme("a"), "")
	line := term.Line{{Text: "a中́👩‍💻é"}}
	var got [][2]string
	for _, segment := range termSegments(colors, line) {
		got = append(got, [2]string{itoa(segment.col), segment.span.Text})
	}
	want := [][2]string{{"0", "a"}, {"1", "中́"}, {"3", "👩‍💻"}, {"5", "é"}}
	if !slices.Equal(got, want) {
		t.Fatalf("字素分段为 %v，想要 %v", got, want)
	}
}

func TestTermGridBackgroundFitsVisibleCells(t *testing.T) {
	colors := theme.Resolve(theme.Find("paper"), theme.FindScheme("a"), "")
	const cellWidth = 8
	line := term.Line{{Text: "中", Bg: term.Color{Kind: 2, R: 49, G: 89, B: 141}}}
	deco := rowDeco{sel: [2]int{2, 10}}
	var cache termGridCache
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(colors.BG).Draw(func(painter *ui.Painter, bounds ui.Rect) {
			cells := termGridCells{bounds: bounds, cols: 4, width: cellWidth}
			paintTermGridRow(painter, &cache, colors, termHighlightTints(colors), line, deco, cells, nil)
		})
	}, 48, 22)
	tester.Frame()
	image := tester.Image()
	panel := color.RGBA{R: colors.BG.R, G: colors.BG.G, B: colors.BG.B, A: 255}
	ansi := color.RGBA{R: 49, G: 89, B: 141, A: 255}
	if image.RGBAAt(0, 0) != ansi || image.RGBAAt(2*cellWidth-1, 0) != ansi {
		t.Fatal("宽字符底色应恰好覆盖两格")
	}
	if image.RGBAAt(2*cellWidth, 0) == ansi || image.RGBAAt(4*cellWidth-1, 0) == panel || image.RGBAAt(4*cellWidth, 0) != panel {
		t.Fatal("选区应从第三格延伸到第四格结束，不覆盖右侧留白")
	}
}

func TestTermGridCurrentMatchTakesPrecedence(t *testing.T) {
	states := make([]termGridMatch, 5)
	termGridMatches(states, []rowHit{{c0: 1, c1: 3, cur: true}, {c0: 2, c1: 8}})
	if want := []termGridMatch{termNoMatch, termCurrentMatch, termCurrentMatch, termMatch, termMatch}; !slices.Equal(states, want) {
		t.Fatalf("当前命中不应被重叠普通命中盖住：%v", states)
	}
}

func TestTermGridHighlightAdaptsContrast(t *testing.T) {
	for _, palette := range theme.Palettes {
		t.Run(palette.ID, func(t *testing.T) {
			colors := theme.Resolve(palette, theme.FindScheme("a"), "")
			tints := termHighlightTints(colors)
			for _, base := range []ui.Color{colors.BG, ui.RGB(49, 89, 141), ui.RGB(230, 222, 245)} {
				for _, style := range []termGridMatch{termNoMatch, termMatch, termCurrentMatch} {
					background := tints.background(base, true, style)
					text := tints.textColor(colors, background, base, true, style)
					if got := gridContrast(text, background); got < 4.5 {
						t.Fatalf("高亮文字的对比度 %.2f 低于 4.5", got)
					}
					if got := tints.textColor(colors, text, base, true, style); got != text {
						t.Fatal("已清晰的前景色应原样保留")
					}
				}
			}
		})
	}
}
