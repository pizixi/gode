package app

import (
	"math"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"gode/internal/kit"
	"gode/internal/term"
	"gode/internal/theme"
)

// 终端的鼠标选择 / 复制、搜索、可点击链接(对标 VS Code 终端与 iTerm2):
//   - 拖动选择,双击选词,三击选行;⌘C 复制选区,⌘A 全选;右键菜单有复制 / 粘贴 / 全选 / 搜索 / 清屏。
//   - ⌘F 在终端里搜索(含历史),Enter 下一个,⇧Enter 上一个,Esc 关闭;命中全部高亮,当前命中更亮。
//   - ⌘ 悬停在 URL 或「路径:行:列」上出现下划线与手型,⌘ 点击:URL 用系统浏览器打开,文件在编辑器里跳到那一行。

// cellPos 是画面里的一格:row 是 Screen.Lines 的下标(含历史),col 是列。
type cellPos struct{ row, col int }

// termSel 是鼠标选区(锚点 a 到当前点 b,含两端)。
type termSel struct {
	on   bool
	a, b cellPos
	drag bool
}

type termDrag struct {
	before     termSel
	x, y       float32
	moved      bool
	nextScroll time.Time
}

const termDragInterval = 45 * time.Millisecond

func (tp *termPanel) cancelSelection() {
	if tp.selFresh {
		tp.sel = tp.drag.before
	}
	tp.selFresh, tp.drag = false, termDrag{}
}

func (a *App) extendTermSelection(tp *termPanel, x, y float32) {
	tp.drag.x, tp.drag.y, tp.drag.moved = x, y, true
	tp.sel.b = a.termCell(tp, x, y)
	tp.sel.on = tp.sel.a != tp.sel.b
	tp.link = nil
}

func (a *App) finishTermSelection(c *ui.Context, tp *termPanel, ev ui.InputEvent) {
	if ev.Canceled {
		tp.cancelSelection()
		return
	}
	if tp.sel.drag {
		a.extendTermSelection(tp, ev.X, ev.Y)
	}
	tp.sel.drag, tp.selFresh, tp.drag = false, false, termDrag{}
	if a.prefs.Bool(pTermCopyOnSelect, false) {
		if text := tp.selectedText(); text != "" {
			a.termClip(c, text)
		}
	}
}

func (a *App) scrollTermSelection(c *ui.Context, tp *termPanel) {
	if !tp.sel.drag || !tp.drag.moved || tp.viewH <= 0 {
		return
	}
	y := tp.drag.y - tp.viewTop
	edge := min(termLineH*.6, tp.viewH/4)
	offset := tp.scrollY()
	var delta float32
	switch {
	case y < edge && offset > 0:
		delta = -min(3, 1+max(0, -y)/termLineH) * termLineH
	case y > tp.viewH-edge && offset < tp.st.MaxY:
		delta = min(3, 1+max(0, y-tp.viewH)/termLineH) * termLineH
	default:
		tp.drag.nextScroll = time.Time{}
		return
	}
	now := c.Now()
	if wait := tp.drag.nextScroll.Sub(now); wait > 0 {
		c.After(wait)
		return
	}
	if tp.scrollBy(delta) {
		a.extendTermSelection(tp, tp.drag.x, tp.drag.y)
		tp.drag.nextScroll = now.Add(termDragInterval)
		if tp.st.Y > 0 && tp.st.Y < tp.st.MaxY {
			c.After(termDragInterval)
		}
	}
}

// termHit 是一处搜索命中(c1 不含)。
type termHit struct{ row, c0, c1 int }

// termFind 是终端内搜索的状态。
type termFind struct {
	open      bool
	openedAt  time.Time
	closingAt time.Time
	query     string
	cs        bool // 区分大小写
	word      bool // 全词
	re        bool // 正则
	hits      []termHit
	cur       int
	key       string // 上次计算命中时的「查询|大小写|画面版本」
	focus     bool   // 下一帧把焦点给搜索框
	composing bool
}

// termLink 是一处可点击的链接。
type termLink struct {
	kind      string // url / file
	target    string // URL 或相对项目的路径
	line, col int
	c0, c1    int // 所在行的列范围(c1 不含)
}

// lineCells 把一行拆成「每列一个字符」:宽字符占两列(第二列为空串),组合字符并入前一格。
func lineCells(ln term.Line) []string {
	return lineCellsInto(ln, nil)
}

func lineCellsInto(ln term.Line, cells []string) []string {
	cells = cells[:0]
	last := -1
	for _, r := range ln {
		for g, w := range r.Cells() {
			switch {
			case w == 0:
				if last >= 0 {
					cells[last] += g
				}
			default:
				last = len(cells)
				cells = append(cells, g)
				for i := 1; i < w; i++ {
					cells = append(cells, "")
				}
			}
		}
	}
	return cells
}

func expandTermCols(cells []string, start, end int) (int, int) {
	for start > 0 && start < len(cells) && cells[start] == "" {
		start--
	}
	for end < len(cells) && cells[end] == "" {
		end++
	}
	return start, end
}

func termLineText(cells []string, lower bool, byByte []int) (string, []int) {
	var text strings.Builder
	byByte = slices.Grow(byByte[:0], len(cells))
	for column, cluster := range cells {
		if lower {
			cluster = strings.ToLower(cluster)
		}
		text.WriteString(cluster)
		for range len(cluster) {
			byByte = append(byByte, column)
		}
	}
	return text.String(), byByte
}

func termMatchCols(cells []string, byByte []int, start, end int) (int, int) {
	if start >= len(byByte) {
		return len(cells), len(cells)
	}
	if start == end {
		return byByte[start], byByte[start]
	}
	return expandTermCols(cells, byByte[start], byByte[end-1]+1)
}

// norm 返回按先后排好的选区两端。
func (s termSel) norm() (from, to cellPos) {
	from, to = s.a, s.b
	if to.row < from.row || to.row == from.row && to.col < from.col {
		from, to = to, from
	}
	return
}

// span 是选区在第 row 行上覆盖的列范围(c1 不含);没有覆盖返回 false。
func (s termSel) span(row, cols int) (c0, c1 int, ok bool) {
	if !s.on {
		return 0, 0, false
	}
	from, to := s.norm()
	if row < from.row || row > to.row {
		return 0, 0, false
	}
	c0, c1 = 0, cols
	if row == from.row {
		c0 = from.col
	}
	if row == to.row {
		c1 = to.col + 1
	}
	c0, c1 = min(max(c0, 0), cols), min(max(c1, 0), cols)
	return c0, c1, c1 > c0
}

// selectedText 取选区文字，只在显式换行处断行。
func (tp *termPanel) selectedText() string {
	if !tp.sel.on || tp.scr == nil {
		return ""
	}
	from, to := tp.sel.norm()
	var text strings.Builder
	last := min(to.row, tp.scr.LineCount()-1)
	for y := max(0, from.row); y <= last; y++ {
		cells := lineCells(tp.scr.LineAt(y))
		var s string
		if c0, c1, ok := tp.sel.span(y, len(cells)); ok {
			c0, c1 = expandTermCols(cells, c0, c1)
			s = strings.Join(cells[c0:c1], "")
		}
		appendTermText(&text, s, tp.scr.SoftWrapped(y), y < last)
	}
	return text.String()
}

// rowsText 取 [from, to) 行的文字:每行去尾部空白,首尾空行去掉。
func (tp *termPanel) rowsText(from, to int) string {
	if tp.scr == nil {
		return ""
	}
	from, to = max(from, 0), min(to, tp.scr.LineCount())
	var text strings.Builder
	for y := from; y < to; y++ {
		line := strings.Join(lineCells(tp.scr.LineAt(y)), "")
		appendTermText(&text, line, tp.scr.SoftWrapped(y), y+1 < to)
	}
	return strings.Trim(text.String(), "\n")
}

func appendTermText(text *strings.Builder, line string, wrapped, more bool) {
	if !wrapped {
		line = strings.TrimRight(line, " ")
	}
	text.WriteString(line)
	if more && !wrapped {
		text.WriteByte('\n')
	}
}

// copyCmdOutput 复制一条命令的输出(命令装饰圆点的点击动作)。
func (a *App) copyCmdOutput(tp *termPanel, from, to int) {
	txt := tp.rowsText(from, to)
	if txt == "" {
		a.toast = "这条命令没有输出"
		return
	}
	a.copyText = txt
	a.redraw() // 点圆点 / 菜单里没有上下文可直接写剪贴板,要一次重绘让 shortcuts 去写
	a.toast = "已复制命令输出(" + itoa(strings.Count(txt, "\n")+1) + " 行)"
	log.Info("复制命令输出", "lines", strings.Count(txt, "\n")+1)
}

func (tp *termPanel) selectAll() {
	if tp.scr == nil || tp.scr.LineCount() == 0 {
		return
	}
	last := tp.scr.LineCount() - 1
	tp.sel = termSel{on: true, a: cellPos{0, 0}, b: cellPos{last, max(0, len(lineCells(tp.scr.LineAt(last)))-1)}}
}

// wordAt 选中 (row, col) 所在的「词」(字母数字与路径 / URL 常见符号连在一起)。
func (tp *termPanel) wordAt(p cellPos) {
	if tp.scr == nil || p.row >= tp.scr.LineCount() {
		return
	}
	cells := lineCells(tp.scr.LineAt(p.row))
	isW := func(i int) bool {
		if i < 0 || i >= len(cells) {
			return false
		}
		g := cells[i]
		if g == "" { // 宽字符后半格:跟随前一格
			return isW2(cells, i)
		}
		r, _ := utf8.DecodeRuneInString(g)
		return r > 127 || r == '_' || r == '-' || r == '.' || r == '/' || r == ':' || r == '~' || r == '@' || r == '%' || r == '+' || r == '=' || r == '?' || r == '&' || r == '#' ||
			(r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
	}
	if !isW(p.col) {
		tp.sel = termSel{on: true, a: p, b: p}
		return
	}
	l, r := p.col, p.col
	for isW(l - 1) {
		l--
	}
	for isW(r + 1) {
		r++
	}
	tp.sel = termSel{on: true, a: cellPos{p.row, l}, b: cellPos{p.row, r}}
}

func isW2(cells []string, i int) bool {
	for j := i - 1; j >= 0; j-- {
		if cells[j] != "" {
			r, _ := utf8.DecodeRuneInString(cells[j])
			return r > 127
		}
	}
	return false
}

func (tp *termPanel) selectLine(p cellPos) {
	if tp.scr == nil || p.row >= tp.scr.LineCount() {
		return
	}
	n := len(lineCells(tp.scr.LineAt(p.row)))
	tp.sel = termSel{on: true, a: cellPos{p.row, 0}, b: cellPos{p.row, max(0, n-1)}}
}

// termCell 把面板内的坐标换成画面格(含滚动偏移与内边距)。
func (a *App) termCell(tp *termPanel, x, y float32) cellPos {
	if tp.scr == nil || tp.cellW <= 0 {
		return cellPos{}
	}
	y -= tp.viewTop
	if tp.viewH > 0 {
		y = min(max(y, 0), math.Nextafter32(tp.viewH, 0))
	}
	row := int(math.Floor(float64((y + tp.scrollY() - padYTerm) / termLineH)))
	col := int(math.Floor(float64((x - padXTerm) / tp.cellW)))
	return cellPos{row: min(max(row, 0), max(0, tp.scr.LineCount()-1)), col: min(max(col, 0), max(0, tp.scr.Cols-1))}
}

// ───────── 链接 ─────────

var (
	reURL  = regexp.MustCompile(`https?://[^\s<>"'` + "`" + `)\]}]+`)
	reFile = regexp.MustCompile(`(?:[A-Za-z]:[\\/]|[\\/]{1,2})?(?:[\p{L}\p{N}_.~-]+[\\/])*` +
		`[\p{L}\p{N}_.-]+\.[A-Za-z0-9]{1,8}(?::\d+(?::\d+)?)?`)
)

// linkAt 找 (row, col) 处的链接:先看 URL,再看存在于项目里的「路径[:行[:列]]」。
func (a *App) linkAt(tp *termPanel, p cellPos) *termLink {
	if tp.scr == nil || p.row >= tp.scr.LineCount() {
		return nil
	}
	cells := lineCells(tp.scr.LineAt(p.row))
	text, byByte := termLineText(cells, false, nil)
	for _, m := range reURL.FindAllStringIndex(text, -1) {
		c0, c1 := termMatchCols(cells, byByte, m[0], m[1])
		if p.col >= c0 && p.col < c1 {
			return &termLink{kind: "url", target: strings.TrimRight(text[m[0]:m[1]], ".,;:"), c0: c0, c1: c1}
		}
	}
	for _, m := range reFile.FindAllStringIndex(text, -1) {
		c0, c1 := termMatchCols(cells, byByte, m[0], m[1])
		if p.col < c0 || p.col >= c1 {
			continue
		}
		raw := text[m[0]:m[1]]
		path, line, col := splitPos(raw)
		if rel, ok := a.projectRel(path); ok {
			return &termLink{kind: "file", target: rel, line: line, col: col, c0: c0, c1: c1}
		}
	}
	return nil
}

// splitPos 拆开「路径:行:列」。
func splitPos(s string) (path string, line, col int) {
	return splitPathRef(s)
}

// projectRel 把终端里的路径换成相对项目的路径,且文件必须真的存在(免得把版本号、域名当成文件)。
func (a *App) projectRel(p string) (string, bool) {
	p = strings.TrimPrefix(p, "./")
	if a.proj != "" && filepath.IsAbs(p) {
		var ok bool
		if a.multiRoot() {
			p, ok = a.wsRelMulti(p)
		} else {
			p, ok = a.underProj(p)
		}
		if !ok {
			return "", false
		}
	}
	p = filepath.ToSlash(p)
	if p == "" || a.ide.fs == nil {
		return "", false
	}
	if _, err := a.ide.fs.Read(p); err != nil {
		return "", false
	}
	return p, true
}

// openLink 打开链接:URL 交给系统浏览器,文件在编辑器里跳到行列。
func (a *App) openLink(l *termLink) {
	switch l.kind {
	case "url":
		a.openURL(l.target)
	case "file":
		a.revealWorkspace()
		line := max(l.line, 1)
		a.jumpTo(l.target, line, max(l.col, 1)-1, max(l.col, 1)-1)
	}
}

// ───────── 搜索 ─────────

// refreshFind 按当前画面重算命中(查询、大小写、画面版本变了才算)。
func (tp *termPanel) refreshFind() {
	f := &tp.find
	if !f.open || tp.scr == nil {
		return
	}
	key := f.query + "|" + map[bool]string{true: "1", false: "0"}[f.cs] +
		map[bool]string{true: "1", false: "0"}[f.word] +
		map[bool]string{true: "1", false: "0"}[f.re] + "|" + itoa(int(tp.scr.Ver))
	if key == f.key {
		return
	}
	f.key = key
	f.hits = f.hits[:0]
	if f.query == "" {
		f.cur = 0
		return
	}
	var re *regexp.Regexp
	query := f.query
	if f.re {
		pat := query
		if !f.cs {
			pat = "(?i)" + pat
		}
		var err error
		re, err = regexp.Compile(pat)
		if err != nil {
			f.cur = 0
			return
		}
	} else if !f.cs {
		query = strings.ToLower(query)
	}
	// 命中只保存行列号，字符格和字节列索引可以在一次查找内复用。
	var cells []string
	var byByte []int
	for y := 0; y < tp.scr.LineCount(); y++ {
		cells = lineCellsInto(tp.scr.LineAt(y), cells)
		var text string
		text, byByte = termLineText(cells, re == nil && !f.cs, byByte)
		matchAt := func(b0, b1 int) {
			c0, c1 := termMatchCols(cells, byByte, b0, b1)
			f.hits = append(f.hits, termHit{y, c0, c1})
		}
		if re != nil {
			for _, m := range re.FindAllStringIndex(text, -1) {
				matchAt(m[0], m[1])
			}
			continue
		}
		for offset := 0; offset < len(text); {
			found := strings.Index(text[offset:], query)
			if found < 0 {
				break
			}
			start := offset + found
			end := start + len(query)
			if f.word && !wordBound(text, start, end) {
				_, size := utf8.DecodeRuneInString(text[start:])
				offset = start + size
				continue
			}
			matchAt(start, end)
			offset = end
		}
	}
	if f.cur >= len(f.hits) {
		f.cur = max(0, len(f.hits)-1)
	}
}

// findStep 跳到下一个(dir=1)/ 上一个(dir=-1)命中并把它滚进视野。
func (a *App) findStep(tp *termPanel, dir int) {
	f := &tp.find
	tp.refreshFind()
	if len(f.hits) == 0 {
		return
	}
	f.cur = (f.cur + dir + len(f.hits)) % len(f.hits)
	h := f.hits[f.cur]
	top := float32(h.row)*termLineH + padYTerm
	tp.st.Y = max(0, top-tp.viewH/2)
}

func (a *App) openTermFind() {
	a.openTerminalFind(a.ide.tpc())
}

func (a *App) openTerminalFind(tp *termPanel) {
	tp.find.open, tp.find.focus, tp.find.openedAt = true, true, a.now()
	tp.find.closingAt = time.Time{}
	if tp.sel.on { // 选中了文字:作为初始查询(同 VS Code)
		if s := tp.selectedText(); s != "" && !strings.Contains(s, "\n") {
			tp.find.query = s
		}
	}
	tp.find.key = ""
}

func (a *App) closeTermFind(tp *termPanel) {
	if tp.find.open && tp.find.closingAt.IsZero() {
		tp.find.closingAt = a.now()
		a.frameSoon()
	}
	if tp.find.closingAt.IsZero() || time.Since(tp.find.closingAt) >= kit.DurFast {
		tp.find.open = false
		tp.find.openedAt, tp.find.closingAt = time.Time{}, time.Time{}
		tp.focusIt = true
		return
	}
	tp.focusIt = true
}

// termFindBar 是终端右上角的搜索条。
func (a *App) termFindBar(c *ui.Context, tp *termPanel) {
	t := a.tk
	f := &tp.find
	// 退场动画放完要真正收尾(open=false):原先只在「再调一次 closeTermFind」时才收尾,
	// 搜索条画没了,状态还是打开 → 命中高亮残留、Esc 仍被拦截
	if f.open && !f.closingAt.IsZero() && time.Since(f.closingAt) >= kit.DurFast {
		f.open = false
		f.openedAt, f.closingAt = time.Time{}, time.Time{}
		tp.focusIt = true
	}
	tp.refreshFind()
	if !f.open && f.closingAt.IsZero() {
		return
	}
	bar := ui.Row(c).Key("tfind").Absolute().Top(6).Right(16).Height(theme.Px(30)).Padding(0, 4, 0, 8).Gap(4).AlignItems(ui.Center).
		Background(t.Raised).Radius(t.RMd()).Border(1, t.Bd2)
	right := tp.rightID != 0
	compact := right && tp.bodyR.W < 328
	if right {
		bar.Left(8).Right(8)
	}
	if compact {
		bar.Wrap().Height(theme.Px(56)).Padding(3, 4, 3, 8)
	}
	if !f.closingAt.IsZero() {
		bar = kit.PopOut(bar, f.closingAt)
		a.frameSoon()
	} else {
		bar = kit.PopIn(bar, f.openedAt)
	}
	defer func() { tp.addOverlay(bar.Bounds()) }()
	query := func() {
		in := ui.TextInputBase(c.Key("tfind-in"), &f.query).FontSize(theme.FsBody).Placeholder("在终端中查找").PlaceholderColor(t.Tx4)
		if right {
			in.Grow(1).MinWidth(0)
		} else {
			in.Width(150)
		}
		if f.focus {
			in.Focus()
			f.focus = false
		}
		f.composing = in.Composing()
		if !f.composing {
			in.OnSubmit(func() { a.findStep(tp, 1) })
		}
		cnt := "无结果"
		switch {
		case f.query == "":
			cnt = ""
		case len(f.hits) > 0:
			cnt = itoa(f.cur+1) + "/" + itoa(len(f.hits))
		}
		ui.Text(c, cnt).FontSize(theme.FsCap).TextColor(map[bool]ui.Color{true: t.Err, false: t.Tx3}[cnt == "无结果"]).FontFeatures("tnum").MinWidth(40)
	}
	tools := func() {
		a.toggleBtn(c, "Aa", &f.cs, "区分大小写")
		a.toggleBtn(c, "ab", &f.word, "全词")
		a.toggleBtn(c, ".*", &f.re, "正则")
		if kit.Ib(c, "chevD", kit.IbOpt{Small: true, Tip: "下一个 Enter"}).Clicked() {
			a.findStep(tp, 1)
		}
		if kit.Ib(c, "chevU", kit.IbOpt{Small: true, Tip: "上一个 ⇧Enter"}).Clicked() {
			a.findStep(tp, -1)
		}
		if kit.Ib(c, "x", kit.IbOpt{Small: true, Tip: "关闭 Esc"}).Clicked() {
			a.closeTermFind(tp)
		}
	}
	bar.Children(func() {
		if !right {
			query()
			tools()
			return
		}
		search := ui.Row(c.Key("right-find-query")).Grow(1).MinWidth(0).Gap(4).AlignItems(ui.Center)
		actions := ui.Row(c.Key("right-find-tools")).Shrink(0).Gap(4).AlignItems(ui.Center)
		if compact {
			search.WidthPercent(100).Shrink(0)
			actions.WidthPercent(100).Justify(ui.End)
		}
		search.Children(query)
		actions.Children(tools)
	})
}

// rowDeco 是一行上要叠的装饰:选区、搜索命中、链接下划线(列范围,c1 不含)。
type rowDeco struct {
	sel  [2]int
	hits []rowHit
	link [2]int
	cmd  int8 // 命令装饰:0 无 / 1 成功 / -1 失败
	// 命令装饰的详情:悬停提示的退出码、点击复制该命令输出
	cmdExit int
	cmdCopy func()
}

type rowHit struct {
	c0, c1 int
	cur    bool
}

func (a *App) rowDeco(tp *termPanel, row, cols int) rowDeco {
	var blocks []term.CmdBlock
	if tp.t != nil {
		blocks = tp.t.CommandBlocks()
	}
	return a.termRowDeco(tp, row, cols, blocks)
}

func (a *App) termRowDeco(tp *termPanel, row, cols int, blocks []term.CmdBlock) rowDeco {
	var d rowDeco
	if c0, c1, ok := tp.sel.span(row, cols); ok {
		if tp.scr != nil && row >= 0 && row < tp.scr.LineCount() && (c0 > 0 || c1 < cols) {
			c0, c1 = expandTermCols(lineCells(tp.scr.LineAt(row)), c0, c1)
		}
		d.sel = [2]int{c0, min(c1, cols)}
	}
	if tp.find.open {
		hits := tp.find.hits
		first := sort.Search(len(hits), func(i int) bool { return hits[i].row >= row })
		for i := first; i < len(hits) && hits[i].row == row; i++ {
			d.hits = append(d.hits, rowHit{hits[i].c0, hits[i].c1, i == tp.find.cur})
		}
	}
	if tp.link != nil && tp.hoverOn && tp.hover.row == row {
		d.link = [2]int{tp.link.c0, tp.link.c1}
	}
	if len(blocks) != 0 && tp.scr != nil {
		abs := tp.scr.LineBase + row
		i := sort.Search(len(blocks), func(i int) bool { return blocks[i].StartRow-1 >= abs })
		for ; i < len(blocks) && blocks[i].StartRow-1 == abs; i++ {
			b := blocks[i]
			// 圆点落在命令行(输出第一行的上一行)上;命令还在跑的块先不画
			if !b.Done || b.StartRow-1 != abs {
				continue
			}
			// 清屏(⌃L)后旧块指向的行已经是空白,不画
			if row < tp.scr.LineCount() && strings.TrimSpace(strings.Join(lineCells(tp.scr.LineAt(row)), "")) == "" {
				break
			}
			d.cmd, d.cmdExit = 1, b.Exit
			if !b.ExitOK {
				d.cmd = -1
			}
			from, to := b.StartRow-tp.scr.LineBase, b.EndRow-tp.scr.LineBase
			d.cmdCopy = func() { a.copyCmdOutput(tp, from, to) }
			break
		}
	}
	return d
}

func wordBound(text string, start, end int) bool {
	isW := func(r rune) bool {
		return r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	before, _ := utf8.DecodeLastRuneInString(text[:start])
	after, _ := utf8.DecodeRuneInString(text[end:])
	return !isW(before) && !isW(after)
}

// termMenu 是终端的右键菜单。
func (a *App) termMenu(c *ui.Context, body ui.Element, tp *termPanel) {
	kit.CtxMenu(body, func(m *ui.Menu) {
		has := tp.selectedText() != ""
		live := tp.t != nil
		copyKey, pasteKey, selectKey := "⌘C", "⌘V", "⌘A"
		findKey, clearKey := a.shortcutDisplay("termFind"), a.shortcutDisplay("termClear")
		if runtime.GOOS == "windows" {
			copyKey, pasteKey, selectKey = "Ctrl+Shift+C", "Ctrl+Shift+V", ""
		}
		if menuItem(m, "复制").Trailing(copyKey).Disabled(!has).Tooltip(map[bool]string{true: "先在终端里选中文字"}[!has]).Chosen() {
			a.copyText = tp.selectedText()
			a.toast = "已复制选中的终端文字"
			a.redraw()
		}
		if menuItem(m, "粘贴").Trailing(pasteKey).Disabled(!live).Tooltip(map[bool]string{true: "终端还没启动"}[!live]).Chosen() && live {
			a.termPasteReq = tp
			a.redraw()
		}
		if menuItem(m, "全选").Trailing(selectKey).Chosen() {
			tp.selectAll()
		}
		m.Separator()
		if menuItem(m, "查找…").Trailing(findKey).Chosen() {
			a.openTerminalFind(tp)
		}
		a.termCommandMenu(m, tp)
		if menuItem(m, "清屏").Trailing(clearKey).Disabled(!live).Tooltip(map[bool]string{true: "终端还没启动"}[!live]).Chosen() && live {
			tp.t.ClearCmdBlocks()
			tp.t.SendText("\x0c") // Ctrl-L
		}
		if tp.rightID == 0 {
			m.Separator()
			if menuItem(m, "新建终端").Disabled(a.proj == "").Tooltip(map[bool]string{true: "演示模式没有真实终端"}[a.proj == ""]).Chosen() {
				a.newTerm()
			}
			if menuItem(m, "关闭终端").Disabled(len(a.ide.tps) < 2).Tooltip(map[bool]string{true: "至少保留一个终端"}[len(a.ide.tps) < 2]).Chosen() {
				a.askCloseTermTab(a.ide.tpSel)
			}
		}
		m.Separator()
		dir := tp.cwd
		if dir == "" {
			dir = a.proj
		}
		if menuItem(m, "在访达中打开当前目录").Disabled(dir == "").Tooltip(map[bool]string{true: "演示模式没有真实目录"}[dir == ""]).Chosen() {
			if runtime.GOOS == "windows" {
				a.openSystemFile(dir)
			} else {
				a.revealInFinder(dir)
			}
		}
		if menuItem(m, "终端设置…").Chosen() {
			a.openSettings("terminal")
		}
	})
}

// termShortcuts 终端相关的快捷键:⌘F 查找、Esc 关查找、⇧Enter 上一个、⌘+ / ⌘- / ⌘0 缩放字号。
func (a *App) termShortcuts(c *ui.Context) bool {
	tp := a.termFocusWithin
	if tp == nil {
		tp = a.termFocus
	}
	if !a.visibleTerminal(tp) {
		return false
	}
	bodyFocused := a.termFocus == tp
	if tp.compose || tp.find.open && tp.find.composing {
		return false
	}
	switch {
	case tp.find.open && c.Shortcut(0, ui.KeyEscape):
		a.closeTermFind(tp)
	case tp.find.open && c.Shortcut(ui.Shift, ui.KeyEnter):
		a.findStep(tp, -1)
	case (bodyFocused || tp.find.open) && a.shortcutHit(c, "termFind"):
		a.openTerminalFind(tp)
	case bodyFocused && tp.t != nil && a.shortcutHit(c, "termClear"):
		if !c.ShortcutRepeated() {
			tp.t.ClearCmdBlocks()
			tp.t.SendText("\x0c")
		}
	case bodyFocused && c.Shortcut(ui.Cmd, ui.KeyEqual), bodyFocused && c.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual):
		a.setTermFont(a.prefs.Int(pTermFont, termFontDefault) + 1)
	case bodyFocused && c.Shortcut(ui.Cmd, ui.KeyMinus):
		a.setTermFont(a.prefs.Int(pTermFont, termFontDefault) - 1)
	case bodyFocused && c.Shortcut(ui.Cmd, ui.Key0):
		a.setTermFont(termFontDefault)
	default:
		return false
	}
	return true
}

// setTermFont 改终端字号(9–24),写偏好并立刻生效。
func (a *App) setTermFont(n int) {
	n = min(max(n, 9), 24)
	a.prefs.Set(pTermFont, n)
	a.applyBehavior()
}
