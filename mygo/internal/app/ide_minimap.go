package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diff"
	"gode/internal/symbols"
)

// 迷你地图贴齐分栏右缘，视口和各类标记直接画在缩略代码上。

const (
	mmRowH  = float32(3.5)
	mmChar  = float32(0.6)
	mmMaxPx = float32(52)

	mmSampleBytes = 104

	mmThumbIdle = 3 * time.Second // 停止滚动后视口底色的保留时间
)

// run 是一行里的一段同色文字(列按字节)。
type run struct {
	a, b int
	kind byte // k 关键字 / s 字符串 / c 注释 / t 类型 / f 函数 / 0 其它
}

// lineRuns 把一行切成着色段:够给缩略图用,不求与编辑器的高亮逐字一致。
func lineRuns(text editor.Snapshot, line int, scratch []run) []run {
	start := text.LineStart(line)
	end := min(text.LineEnd(line), start+mmSampleBytes)
	ln := strings.TrimRight(text.Slice(start, end), " \t\r")
	out := scratch[:0]
	i := 0
	for i < len(ln) {
		ch := ln[i]
		switch {
		case ch == ' ' || ch == '\t':
			i++
		case ch == '/' && i+1 < len(ln) && ln[i+1] == '/' || ch == '#' && strings.TrimSpace(ln)[0] == '#':
			out = append(out, run{i, len(ln), 'c'})
			return out
		case ch == '"':
			j := i + 1
			for j < len(ln) && ln[j] != '"' {
				if ln[j] == '\\' {
					j++
				}
				j++
			}
			if j < len(ln) {
				j++
			}
			out = append(out, run{i, min(j, len(ln)), 's'})
			i = min(j, len(ln))
		case symbols.IsWordByte(ch):
			j := i
			for j < len(ln) && symbols.IsWordByte(ln[j]) {
				j++
			}
			w := ln[i:j]
			k := byte(0)
			switch {
			case symbols.IsKeyword(w):
				k = 'k'
			case w[0] >= 'A' && w[0] <= 'Z':
				k = 't'
			case j < len(ln) && ln[j] == '(':
				k = 'f'
			}
			out = append(out, run{i, j, k})
			i = j
		default:
			j := i
			for j < len(ln) && !symbols.IsWordByte(ln[j]) && ln[j] != ' ' && ln[j] != '"' {
				j++
			}
			if j == i {
				j++
			}
			out = append(out, run{i, j, 'p'})
			i = j
		}
	}
	return out
}

// gitMarks 对比 HEAD 与当前文本,给每个改动行一个标记:+ 新增 / ~ 修改 / - 其后有删除。键是新文件里的 0 起行号。
func gitMarks(head, cur string) map[int]byte {
	out := map[int]byte{}
	ls := diff.ChangedLines(head, cur)
	for i, l := range ls {
		switch l.Kind {
		case diff.Add:
			k := byte('+')
			if i > 0 && ls[i-1].Kind == diff.Del || i+1 < len(ls) && ls[i+1].Kind == diff.Del {
				k = '~'
			}
			out[l.NewNo-1] = k
		case diff.Del:
			// 紧挨着的新增行已标 ~;孤立的删除标在下一行
			if i+1 < len(ls) && ls[i+1].Kind == diff.Same && ls[i+1].NewNo > 0 {
				out[ls[i+1].NewNo-1] = '-'
			}
		}
	}
	return out
}

type mmInfo struct {
	source, base *editor.Buffer
	ver          uint64
	query        string
	cs           bool
	git          map[int]byte
	found        []int // 搜索命中的行
}

// overlayInfo 取(或重算)标签的地图叠加数据。
func (a *App) overlayInfo(tb *ideTab) *mmInfo {
	ver := tb.buf.Version()
	q, cs := tb.findQuery()
	prev := tb.mm
	var base *editor.Buffer
	if tb.baseline != nil {
		base = tb.baseline.buffer
	}
	sameVersion := prev != nil && prev.source == tb.buf && prev.ver == ver
	sameGit := sameVersion && prev.base == base
	sameQuery := sameVersion && prev.query == q && prev.cs == cs
	if sameGit && sameQuery {
		return prev
	}
	m := &mmInfo{source: tb.buf, base: base, ver: ver, query: q, cs: cs}
	if sameGit {
		m.git = prev.git
	} else if base != nil && base != tb.buf {
		m.git = gitMarks(tb.baseline.text, tb.buf.String())
	}
	if sameQuery {
		m.found = prev.found
	} else if q != "" {
		if !cs {
			q = strings.ToLower(q)
		}
		text := tb.buf.Snapshot()
		for i := range min(text.LineCount(), minimapMarkLines) {
			ln := text.Line(i)
			if !cs {
				ln = strings.ToLower(ln)
			}
			if strings.Contains(ln, q) {
				m.found = append(m.found, i)
			}
		}
	}
	tb.mm = m
	return m
}

func (a *App) mmWidth(tb *ideTab) float32 {
	if a.wsNarrowMM(tb) || !a.prefs.Bool(pMinimap, true) {
		return 0
	}
	switch a.prefs.Int(pMmWidth, 1) {
	case 0:
		return 48
	case 2:
		return 80
	default:
		return 64
	}
}

func (a *App) mmGitColor(kind byte) ui.Color {
	switch kind {
	case '~':
		return a.tk.Info
	case '-':
		return a.tk.Err
	default:
		return a.tk.Ok
	}
}

// 按下时锁定拖动行程，软换行或折叠改变视口覆盖的行数时仍保持抓取点。
type mmPointer struct {
	dragging bool
	grab     float32
	start    mmGeom
	view     float32
	total    float32
}

func (p *mmPointer) input(tb *ideTab, ev ui.InputEvent) bool {
	st := tb.st
	switch ev.Kind {
	case ui.InputScroll:
		if ev.DY == 0 || ev.Mods&ui.Shift != 0 {
			return false
		}
		before := st.ScrollY()
		st.SetScrollY(before + float64(ev.DY))
		return st.ScrollY() != before
	case ui.InputPointerDown:
		if ev.Button != 0 || st.ViewportHeight() <= 0 {
			return false
		}
		p.view = float32(st.ViewportHeight())
		n := tb.buf.LineCount()
		p.start, p.total = mmGeometry(st, n, p.view)
		if p.total <= p.view {
			return false
		}
		y := ev.Y - mmPad
		g := p.start
		if y < g.top || y > g.top+g.h {
			line := max(0, int((y+g.off)/mmRowH))
			if line >= n {
				st.SetScrollY(float64(p.total - p.view))
			} else {
				if query, _ := tb.findQuery(); query != "" {
					unfoldLineForNav(tb, line)
				}
				st.SetScrollY(st.LineTop(line) - float64(p.view)/2)
			}
		}
		p.grab = y - float32(st.ScrollY())/(p.total-p.view)*(g.visH-g.h)
		p.dragging = true
		return true
	case ui.InputPointerMove:
		if p.dragging {
			st.SetScrollY(float64(p.start.scrollFor(ev.Y-mmPad-p.grab, p.total, p.view)))
			return true
		}
	case ui.InputPointerUp:
		if ev.Button == 0 && p.dragging {
			p.dragging = false
			return true
		}
	}
	return false
}

func (a *App) mmViewportOpacity(c *ui.Context, tb *ideTab, hover, drag bool) float32 {
	now := a.now()
	y := tb.st.ScrollY()
	if tb.mmInit && y != tb.mmY {
		tb.mmAt = now
	}
	tb.mmY, tb.mmInit = y, true
	switch {
	case drag:
		return .18
	case hover || a.prefs.Int(pMmSlider, 0) == 1:
		return .10
	}
	if remaining := tb.mmAt.Add(mmThumbIdle).Sub(now); !tb.mmAt.IsZero() && remaining > 0 {
		c.After(remaining)
		return .05
	}
	return 0
}

func (a *App) minimap(c *ui.Context, tb *ideTab) {
	mmW := a.mmWidth(tb)
	if mmW == 0 {
		return
	}
	t := a.tk
	st := tb.st
	n := tb.buf.LineCount()
	info := a.overlayInfo(tb)
	wordLines := tb.currentWordHighlights().lines
	git := info.git
	if !a.prefs.Bool(pMmGit, true) {
		git = nil
	}
	box := ui.Box(c).Key("mm-" + tb.id).Width(mmW).FillHeight().Shrink(0).Clip().KeepFocus()
	pointer := ui.Local(box, "pointer", func() mmPointer { return mmPointer{} })
	box.HandleInput(func(ev ui.InputEvent) bool { return pointer.input(tb, ev) })
	_, y, over := box.PointerPosition()
	hoverMap := box.Hovered() && over
	opacity := a.mmViewportOpacity(c, tb, hoverMap, pointer.dragging)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		g, total := mmGeometry(st, n, r.H)
		y0 := r.Y + mmPad - g.off // 内容比框高时,地图内容随滚动比例上移
		first := max(int(g.off/mmRowH)-1, 0)
		last := min(int((g.off+g.visH)/mmRowH)+2, n) // 只画框里看得见的行
		if opacity > 0 && total > r.H {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + mmPad + g.top, W: mmW, H: g.h}, t.Tx1.Alpha(opacity), 0)
		}
		hoverLine := int((y - mmPad + g.off) / mmRowH)
		if hoverMap && y >= mmPad && hoverLine >= 0 && hoverLine < n {
			p.Fill(ui.Rect{X: r.X, Y: y0 + float32(hoverLine)*mmRowH - .5, W: mmW, H: mmRowH + 1}, t.Info.Alpha(.25), 0)
		}
		if a.scopeOn() {
			snap := a.scopeSnapshot(tb)
			if snap.inner >= 0 && snap.inner < len(snap.syms) {
				s := snap.syms[snap.inner]
				end := s.End
				if end >= n {
					end = n - 1
				}
				if s.Line <= end && s.Line < n {
					yy := y0 + float32(s.Line)*mmRowH
					hh := float32(end-s.Line+1) * mmRowH
					p.Fill(ui.Rect{X: r.X, Y: yy, W: 2, H: hh}, t.Ac.Alpha(.7), 0)
				}
			}
		}
		band := func(lines []int, col ui.Color) {
			begin, _ := slices.BinarySearch(lines, first)
			for _, line := range lines[begin:] {
				if line >= last {
					break
				}
				p.Fill(ui.Rect{X: r.X, Y: y0 + float32(line)*mmRowH - .5, W: mmW, H: mmRowH}, col, 0)
			}
		}
		band(wordLines, t.Info.Alpha(.20))
		band(info.found, t.Warn.Alpha(.38))
		// 语法色块(只画框里看得见的行,避免长文件每帧白画几千行)
		text := tb.buf.Snapshot()
		var scratch [mmSampleBytes]run
		right := min(mmW-4, 6+mmMaxPx)
		for i := first; i < last; i++ {
			if kind := git[i]; kind != 0 {
				p.Fill(ui.Rect{X: r.X, Y: y0 + float32(i)*mmRowH - .5, W: 2, H: mmRowH}, a.mmGitColor(kind), 0)
			}
			for _, rn := range lineRuns(text, i, scratch[:]) {
				x := 6 + float32(rn.a)*mmChar
				if x >= right {
					break
				}
				col := t.Tx3.Alpha(.5)
				switch rn.kind {
				case 'k':
					col = t.SynKw.Alpha(.75)
				case 's':
					col = t.SynStr.Alpha(.75)
				case 'c':
					col = t.SynCom.Alpha(.55)
				case 't':
					col = t.SynType.Alpha(.75)
				case 'f':
					col = t.SynFn.Alpha(.75)
				case 'p':
					col = t.Tx3.Alpha(.35)
				}
				w := float32(rn.b-rn.a) * mmChar
				p.Fill(ui.Rect{X: r.X + x, Y: y0 + float32(i)*mmRowH, W: min(w, right-x), H: 2}, col, 1)
			}
		}
		if line := st.CursorPos().Line; line >= first && line < last {
			p.Fill(ui.Rect{X: r.X, Y: y0 + float32(line)*mmRowH, W: mmW, H: 1}, t.Ac.Alpha(.8), 0)
		}
		for _, d := range st.Diagnostics() {
			if line := text.LineOf(d.Start); line >= first && line < last {
				p.Fill(ui.Rect{X: r.X + mmW - 4, Y: y0 + float32(line)*mmRowH, W: 4, H: 2}, st.Theme.SeverityColor(d.Severity), 0)
			}
		}
	})
}
