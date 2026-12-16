package app

import (
	"math"
	"sort"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"gode/internal/diag"
	"gode/internal/lsp"
	"gode/internal/symbols"
)

var linkLog = diag.L("ide-link")

// linkMemo 缓存「单词 → 是否有定义」,避免指针每动一下就扫一遍符号索引 / LSP。
type linkMemo struct {
	word string
	path string
	off  int
	ok   bool
	at   uint64 // 缓存时的缓冲区版本,变了就重算
	lsp  int8   // -1 未查,0 无定义,1 有定义
}

// edTextPad 是行号栏右边到第一列字符之间的内边距(实测 5~6pt)。
const edTextPad = 6.0

// edGutterW 复现库的 gutterWidth:行号(至少 3 位)+ 折叠箭头 + Git 竖条 + 4px 留白。
// 行号位数随总行数变,所以不能用常量 edGutter(那只是 3 位数、无 Git 条时的近似)。
func edGutterW(tb *ideTab) float32 {
	if tb == nil || tb.st == nil || tb.buf == nil {
		return edGutter
	}
	cw := edChar * edScale
	w := float32(0)
	if tb.st.LineNumbers != editor.LineNumbersOff {
		digits := len(itoa(tb.buf.LineCount()))
		if digits < 3 {
			digits = 3
		}
		w += float32(digits)*cw + cw*1.5
	}
	if !tb.st.NoFolding {
		w += 20 * edScale * 0.8
	}
	if tb.st.DiffBase != nil {
		w += 6
	}
	if w > 0 {
		w += 4
	}
	return float32(math.Ceil(float64(w)))
}

func definitionWordAt(tb *ideTab, x, y float32) (string, int) {
	st := tb.st
	if x < st.TextX() || y < 0 || float64(y) >= st.ViewportHeight() {
		return "", 0
	}
	contentY := st.ScrollY() + float64(y)
	line := sort.Search(tb.buf.LineCount(), func(line int) bool { return st.LineTop(line) > contentY }) - 1
	if line < 0 {
		return "", 0
	}
	text := tb.buf.Line(line)
	base := tb.buf.Offset(editor.Pos{Line: line})
	caret := func(column int) (ui.Rect, bool) {
		for column > 0 && column < len(text) && !utf8.RuneStart(text[column]) {
			column--
		}
		return st.Rect(base + column)
	}
	column := sort.Search(len(text)+1, func(column int) bool {
		rect, ok := caret(column)
		return !ok || rect.Y > y || y < rect.Y+rect.H && rect.X > x
	}) - 1
	if column < 0 || column >= len(text) || !symbols.IsWordByte(text[column]) {
		return "", 0
	}
	if rect, ok := caret(column); !ok || y < rect.Y || y >= rect.Y+rect.H || x < rect.X {
		return "", 0
	}
	word, start, _ := symbols.WordAt(text, column)
	return word, base + start
}

func (a *App) linkJumpable(tb *ideTab, w string, off int) bool {
	if w == "" || symbols.IsKeyword(w) {
		return false
	}
	c := a.ide.linkMemo
	ver := tb.buf.Version()
	if c.word != w || c.path != tb.path || c.at != ver || c.off != off {
		_, found := a.ide.firstDef(w, tb.path)
		c = linkMemo{word: w, path: tb.path, off: off, ok: found, at: ver, lsp: -1}
		a.ide.linkMemo = c
	}
	if c.ok || c.lsp >= 0 {
		return c.ok
	}
	if s := a.lspReadyFor(tb.path); s != nil {
		a.linkProbeDef(tb, off, w, ver, s)
	}
	return false
}

func (a *App) linkProbeDef(tb *ideTab, off int, w string, ver uint64, s *lspSess) {
	key := tb.path + ":" + itoa(off)
	if a.ide.linkProbe == key {
		return
	}
	a.ide.linkProbe = key
	uri := lsp.PathToURI(a.absPath(tb.path))
	pos := lspPos(tb, off)
	a.lspJob("link", s, func() func() {
		locs, err := s.c.Definition(uri, pos)
		has := err == nil && len(locs) > 0
		return func() {
			a.ide.linkProbe = ""
			if tb.buf == nil || tb.buf.Version() != ver {
				return
			}
			lv := int8(0)
			if has {
				lv = 1
			}
			a.ide.linkMemo = linkMemo{word: w, path: tb.path, off: off, ok: has, at: ver, lsp: lv}
			if has {
				linkLog.Debug("⌘ 悬停:有定义", "path", tb.path, "词", w)
			}
			a.frameSoon()
		}
	})
}

func (a *App) editorWithDefinitionLink(c *ui.Context, tb *ideTab) ui.Element {
	surface := ui.Column(c.Key("ed-surface-" + tb.id)).Grow(1).MinWidth(0).FillHeight().Clip()
	tb.definitionHover = false
	if !tb.diff && !tb.st.NoDefinitionClick && c.Modifiers() == ui.Cmd && surface.Hovered() {
		if x, y, over := surface.PointerPosition(); over {
			word, start := definitionWordAt(tb, x, y)
			tb.definitionHover = a.linkJumpable(tb, word, start)
		}
	}
	tb.st.NoDefinitionLink = !tb.definitionHover
	var view ui.Element
	surface.Children(func() {
		// MyGo 的两个方向共用开关。自动换行时可以一起关闭。
		// 长行保留底部横条，把原生纵轨排到裁剪区外，让正文一直延伸到迷你地图。
		st := tb.st
		st.NoScrollbars = st.SoftWrap
		st.Scrollbar = ui.ScrollbarStyle{}
		if !st.SoftWrap {
			ink := a.tk.Tx1
			st.Scrollbar = ui.ScrollbarStyle{
				TrackWidth: 10, ThumbWidth: 10, MinLength: 20, Square: true, Flush: true,
				Thumb: ink.Alpha(.18), Hover: ink.Alpha(.29), Active: ink.Alpha(.40),
			}
		}
		view = editor.View(c.Key("ed-"+tb.id), st).Absolute().Left(0).Right(-st.Scrollbar.TrackWidth).Top(0).Bottom(0)
	})
	return view
}
