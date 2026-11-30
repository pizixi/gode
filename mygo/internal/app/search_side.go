package app

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

type searchJump struct {
	id, version uint64
	match       searchMatch
	from, to    int
	resolved    bool
}

// openSearchMatch 在实际持有标签的分栏定位，侧边预览指定第二分栏。
func (a *App) openSearchMatch(m searchMatch, side bool) {
	d := a.ide
	d.navMark()
	pane := d.paneSel
	if side {
		a.openSide(m.Path, true)
		pane = 1
	} else if d.splitDir != 0 && d.tabOn(m.Path, d.paneTabs(pane)) == nil && d.tabOn(m.Path, d.paneTabs(1-pane)) != nil {
		pane = 1 - pane
	}
	d.paneSel = pane
	if d.tabOn(m.Path, d.paneTabs(pane)) == nil {
		d.openFile(m.Path, false)
	}
	tb := d.tabOn(m.Path, d.paneTabs(pane))
	if tb == nil {
		return
	}
	*d.paneActive(pane), d.sel = tb.id, m.Path
	if isMarkdownFile(m.Path) {
		tb.mdMode = mdSource
	}
	key := mkey(m)
	if m.Line == 0 && strings.HasPrefix(m.Text, "\ufeff") {
		m.Text = strings.TrimPrefix(m.Text, "\ufeff")
		m.Col, m.End = max(0, m.Col-1), max(0, m.End-1)
	}
	a.sr.selMatch = key
	a.sr.markSeq++
	tb.searchMark = a.sr.markSeq
	a.sr.mark = searchJump{id: tb.searchMark, match: m}
	d.navPush(navPos{m.Path, m.Line, runeIndexToByte(m.Text, m.Col)})
}

func (a *App) resolveSearchJump(tb *ideTab) {
	mark := &a.sr.mark
	if mark.id == 0 || mark.id != tb.searchMark || mark.resolved {
		return
	}
	m := mark.match
	mark.resolved, mark.match = true, searchMatch{}
	line := tb.buf.Line(m.Line)
	from, to := runeIndexToByte(line, m.Col), runeIndexToByte(line, m.End)
	if line != m.Text {
		// 旧结果仍可跳转到该行。编辑后只标记经搜索核实的文字。
		to = from
	}
	tb.reveal = &[3]int{m.Line, from, to}
	mark.from = tb.buf.Offset(editor.Pos{Line: m.Line, Col: from})
	mark.to = tb.buf.Offset(editor.Pos{Line: m.Line, Col: to})
	mark.version = tb.buf.Version()
}

func (a *App) appendSearchHighlight(tb *ideTab, backgrounds []editor.TextBackground) []editor.TextBackground {
	mark := &a.sr.mark
	if mark.id != 0 && mark.id == tb.searchMark && mark.resolved && mark.version == tb.buf.Version() && mark.to > mark.from {
		return append(backgrounds, editor.TextBackground{Start: mark.from, End: mark.to, Color: a.tk.Warn.Alpha(.36)})
	}
	return backgrounds
}
