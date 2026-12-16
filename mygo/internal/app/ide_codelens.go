package app

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/symbols"
	"gode/internal/theme"
)

type lensCount struct{ refs, tests int }

type lensState struct {
	first, last             int
	file                    string
	version, symbols, files uint64
	counts                  map[int]lensCount
	cancel                  context.CancelFunc
	readyAt                 time.Time
}

func (tab *ideTab) stopLens() {
	if tab.lens != nil && tab.lens.cancel != nil {
		tab.lens.cancel()
	}
	tab.lens = nil
}

func (a *App) lensCounts(c *ui.Context, tab *ideTab, first, last int, syms []symbols.Symbol) map[int]lensCount {
	d, state := a.ide, tab.lens
	if state == nil || state.file != tab.path || state.version != tab.buf.Version() || state.symbols != d.symEpoch || state.files != d.filesEpoch || first < state.first || last > state.last {
		tab.stopLens()
		margin := max(last-first, 12)
		state = &lensState{file: tab.path, first: first - margin, last: last + margin, version: tab.buf.Version(), symbols: d.symEpoch, files: d.filesEpoch, readyAt: a.now().Add(160 * time.Millisecond)}
		tab.lens = state
	}
	if state.counts != nil || state.cancel != nil {
		return state.counts
	}
	if delay := state.readyAt.Sub(a.now()); delay > 0 && a.win != nil {
		c.After(delay)
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	state.cancel = cancel
	index := d.indexSnapshot()
	a.bg("更新 CodeLens", func() func() {
		defer cancel()
		defer diag.SpanSlow("ide", "更新 CodeLens", 150*time.Millisecond)()
		counts := state.collect(ctx, index, syms)
		return func() {
			if tab.lens == state && d.fs == index.fs {
				state.counts = counts
			}
		}
	})
	return state.counts
}

// 同一批声明只扫描项目一次，引用计数与引用列表沿用相同的单词边界和上限。
func (state *lensState) collect(ctx context.Context, index *ide, syms []symbols.Symbol) map[int]lensCount {
	counts := make(map[int]lensCount)
	words := make(map[string]int)
	declarations := make(map[int]string)
	var targets []symbols.Symbol
	for _, sym := range syms {
		if sym.Line < state.first || sym.Line > state.last {
			continue
		}
		switch sym.Kind {
		case "fn", "struct", "class", "type", "trait":
			targets = append(targets, sym)
			words[sym.Name] = 0
			declarations[sym.Line] = sym.Name
		}
	}
	if len(words) == 0 {
		return counts
	}
	if index.filesCache == nil {
		index.filesCache, _ = collectProjectFiles(ctx, index.fs)
	}
	for _, name := range index.codeFiles() {
		if ctx.Err() != nil {
			return nil
		}
		src, ok := index.fileText(name)
		if !ok {
			continue
		}
		row := 0
		for line := range strings.SplitSeq(src, "\n") {
			line = codePart(line)
			for i := 0; i < len(line); {
				if !symbols.IsWordByte(line[i]) {
					i++
					continue
				}
				start := i
				for i < len(line) && symbols.IsWordByte(line[i]) {
					i++
				}
				word := line[start:i]
				if n, found := words[word]; found && n < 500 {
					words[word] = n + 1
					if name == state.file && word == declarations[row] {
						count := counts[row]
						count.refs++
						counts[row] = count
					}
				}
			}
			row++
		}
	}
	worker := App{ide: index}
	tab := &ideTab{path: state.file}
	for _, sym := range targets {
		if ctx.Err() != nil {
			return nil
		}
		refs := words[sym.Name] - counts[sym.Line].refs
		counts[sym.Line] = lensCount{refs: refs, tests: worker.testsForSymbol(tab, sym)}
	}
	return counts
}

// CodeLens 叠层:库没有独立 CodeLens 行,在符号声明行上方画可点胶囊。
func (a *App) codeLens(c *ui.Context, tb *ideTab) {
	if tb == nil || tb.st == nil || tb.buf == nil || tb.diff || tb.virt != "" {
		return
	}
	if !a.projectBool("editor.codelens", false) {
		tb.stopLens()
		return
	}
	first, last := tb.st.VisibleLines()
	if last <= first {
		return
	}
	stickyRows := a.stickyRows(tb, first)
	codelensTop := 8 + float32(stickyRows)*24*edScale
	right := a.mmWidth(tb) + 24
	syms := a.ide.fileSyms(tb.path)
	counts := a.lensCounts(c, tb, first, last, syms)
	if len(counts) == 0 {
		return
	}
	t := a.tk
	for _, s := range syms {
		if s.Kind == "h" || s.Line < first-1 || s.Line > last+1 {
			continue
		}
		if s.Kind != "fn" && s.Kind != "struct" && s.Kind != "class" && s.Kind != "type" && s.Kind != "trait" {
			continue
		}
		// LineTop / ScrollY 单位就是 DIP(已含字号缩放),不能再乘行高。
		// 库没有行间小部件,胶囊画在声明行右端(不盖住上一行的注释)。
		lineH := edLineH * edScale
		y := float32(tb.st.LineTop(s.Line)-tb.st.ScrollY()) + (lineH-14*edScale)/2
		// 光标行正显示行内追溯(作者 · 时间 · 提交说明,接在行尾、会一路延伸到右侧),
		// 和靠右的胶囊画在同一位置会叠成乱码:追溯优先,光标离开这一行胶囊就回来。
		if tb.blameShown && s.Line == tb.st.CursorPos().Line {
			continue
		}
		// 声明行太长会和胶囊相撞:按字符数估算,放不下就不画(宁缺勿叠)。
		avail := float32(420)
		if tb.codeWidth > 0 {
			avail = tb.codeWidth - edGutter*edScale - right - 150
		}
		if float32(len([]rune(tb.buf.Line(s.Line))))*edChar*edScale > avail {
			continue
		}
		if y < codelensTop-lineH || s.Line < first || s.Line > last {
			continue
		}
		count := counts[s.Line]
		n, tc := count.refs, count.tests
		if n == 0 && tc == 0 {
			continue
		}
		lbl := itoa(n) + " 个引用"
		if tc > 0 {
			lbl += " · " + itoa(tc) + " 测试"
		}
		row := ui.Row(c).Key("cl-" + itoa(s.Line)).Absolute().Right(right).Top(y).Height(14 * edScale).Gap(8).AlignItems(ui.Center).
			FontSize(theme.FsMicro).TextColor(t.Tx4)
		row.Children(func() {
			link := ui.Text(c, lbl).Cursor(ui.CursorPointer).TextColor(t.Tx3)
			if link.Clicked() {
				a.showRefs(s.Name)
			}
		})
	}
}
