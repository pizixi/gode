package app

import (
	"maps"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/symbols"
	"gode/internal/theme"
	"gode/internal/workspace"
)

// 编辑器的「跳转」能力:转到定义、引用、悬停、补全、重命名、前进后退。
// 数据来自 symbols.go 的文本符号索引(不是语言服务器);界面上的措辞不暗示精确的语义分析。

// ───────── 导航历史 ─────────

// navPos 是一个光标位置(记录的是位置,不是标签)。
type navPos struct {
	id        string
	line, col int
	utf16     bool
}

// curPos 是当前文件标签里的光标位置。
func (d *ide) curPos() (navPos, bool) {
	t := d.cur()
	if t == nil || t.isVirt() || t.diff || t.st == nil || t.buf == nil {
		return navPos{}, false
	}
	p := t.st.CursorPos()
	return navPos{id: t.id, line: p.Line, col: p.Col}, true
}

// navMark 把「现在的位置」写进历史的当前项(没有历史就建一个)。
func (d *ide) navMark() {
	p, ok := d.curPos()
	if !ok {
		return
	}
	if len(d.nav) == 0 {
		d.nav, d.ni = []navPos{p}, 0
		return
	}
	d.nav[d.ni] = p
}

// navPush 记下一次跳转的目的地:丢掉「前进」那一半,压入新位置。
func (d *ide) navPush(p navPos) {
	if len(d.nav) == 0 {
		d.nav, d.ni = []navPos{p}, 0
		return
	}
	d.nav = append(d.nav[:d.ni+1], p)
	if len(d.nav) > 50 {
		d.nav = d.nav[len(d.nav)-50:]
	}
	d.ni = len(d.nav) - 1
}

func (d *ide) canBack() bool    { return d.ni > 0 }
func (d *ide) canForward() bool { return d.ni+1 < len(d.nav) }

// navGo 沿历史后退(-1)/ 前进(+1)。
func (a *App) navGo(dir int) {
	d := a.ide
	n := d.ni + dir
	if n < 0 || n >= len(d.nav) {
		return
	}
	d.navMark()
	d.ni = n
	p := d.nav[n]
	a.jumpFile(p.id, fileJump{line: p.line, start: p.col, end: p.col, utf16: p.utf16, history: true})
}

// jumpTo 是所有「跳转」的出口:先记下现在的位置,打开目标,再把目标压入历史。
func (a *App) jumpTo(p string, line, col, end int) {
	a.jumpFile(p, fileJump{line: line, start: col, end: end})
}

// ───────── 符号与文本缓存 ─────────

type symEntry struct {
	ver  uint64
	syms []symbols.Symbol
}

const (
	localIndexFileLimit = 400 << 10
	localIndexTextLimit = 16 << 20
)

// indexSnapshot 仅复制索引数据和不可变的正文快照，后台任务独立填充缓存。
func (d *ide) indexSnapshot() *ide {
	index := &ide{fs: d.fs, filesCache: d.filesCache, symCache: maps.Clone(d.symCache), textCache: maps.Clone(d.textCache), textCacheBytes: d.textCacheBytes, indexOpen: make(map[string]editor.Snapshot)}
	for _, group := range [][]*ideTab{d.tabs, d.tabs2} {
		for _, tab := range group {
			if isFileTab(tab) && !tab.diff && tab.buf != nil {
				index.indexOpen[tab.path] = tab.buf.Snapshot()
			}
		}
	}
	return index
}

// fileText 返回文件内容:已打开的取缓冲区(含未保存修改),其余读磁盘并缓存。
func (d *ide) fileText(p string) (string, bool) {
	if snap, ok := d.indexOpen[p]; ok {
		return snap.String(), true
	}
	if t := d.tab(p); t != nil {
		if t.buf != nil {
			return t.buf.String(), true
		}
		if t.textLoad != nil || t.restoring || t.err != "" {
			return "", false
		}
	}
	if s, ok := d.textCache[p]; ok {
		return s, true
	}
	defer diag.SpanSlow("ide", "读取本地索引正文", 100*time.Millisecond)()
	text, err := workspace.ReadLimit(d.fs, p, localIndexFileLimit)
	if err != nil || strings.IndexByte(text, 0) >= 0 {
		return "", false
	}
	if d.textCacheBytes+len(text) <= localIndexTextLimit {
		if d.textCache == nil {
			d.textCache = map[string]string{}
		}
		d.textCache[p] = text
		d.textCacheBytes += len(text)
	}
	return text, true
}

// fileSyms 返回文件的符号(随缓冲区版本重算)。
func (d *ide) fileSyms(p string) []symbols.Symbol {
	if symbols.Lang(p) == "" {
		return nil
	}
	var ver uint64
	if snap, ok := d.indexOpen[p]; ok {
		ver = snap.Version() + 1
	} else if t := d.tab(p); t != nil && t.buf != nil {
		ver = t.buf.Version() + 1
	}
	if e, ok := d.symCache[p]; ok && e.ver == ver {
		return e.syms
	}
	src, ok := d.fileText(p)
	if !ok {
		return nil
	}
	if d.symCache == nil {
		d.symCache = map[string]symEntry{}
	}
	defer diag.SpanSlow("ide", "解析本地符号", 100*time.Millisecond)()
	e := symEntry{ver, symbols.Parse(p, src)}
	d.symCache[p] = e
	return e.syms
}

// invalidate 磁盘内容变了(保存 / 替换 / 刷新)后丢掉读盘缓存。
func (d *ide) invalidate() {
	d.symEpoch++
	d.textCache, d.symCache = nil, nil
	d.textCacheBytes = 0
}

// codeFiles 是索引范围内的源码文件(同扩展名支持的语言,封顶 600 个)。
func (d *ide) codeFiles() []string {
	var out []string
	for _, p := range d.allFiles() {
		if symbols.Lang(p) != "" {
			out = append(out, p)
			if len(out) >= 600 {
				break
			}
		}
	}
	return out
}

// defHit 是一处定义。
type defHit struct {
	path string
	sym  symbols.Symbol
}

// findDefs 找名字为 name 的声明,当前文件排最前。
func (d *ide) findDefs(name, here string) []defHit {
	return d.findDefsIn(name, here, d.codeFiles())
}

func (d *ide) firstDef(name, here string) (defHit, bool) {
	if local := d.findDefsIn(name, here, []string{here}); len(local) != 0 {
		return local[0], true
	}
	if matches := d.findDefs(name, here); len(matches) != 0 {
		return matches[0], true
	}
	return defHit{}, false
}

func (d *ide) findDefsIn(name, here string, files []string) []defHit {
	var out []defHit
	for _, p := range files {
		for _, s := range d.fileSyms(p) {
			if s.Name == name && s.Kind != "h" && s.Kind != "mod" || s.Kind == "impl" && s.Name == "impl "+name {
				out = append(out, defHit{p, s})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := rank(out[i], here), rank(out[j], here)
		return ri < rj
	})
	return out
}

func rank(h defHit, here string) int {
	r := 0
	if h.path != here {
		r += 10
	}
	if h.sym.Kind == "impl" {
		r += 5
	}
	return r
}

// refItem 是引用列表里的一行。
type refItem struct {
	path      string
	line, col int
	text      string
}

// findRefs 搜项目里整词出现 word 的位置(封顶 500)。
func (d *ide) findRefs(word string) []refItem {
	var out []refItem
	for _, p := range d.codeFiles() {
		src, ok := d.fileText(p)
		if !ok || !strings.Contains(src, word) {
			continue
		}
		lineNumber := 0
		for line := range strings.SplitSeq(src, "\n") {
			hits := symbols.WordHits(codePart(line), word)
			var text string
			if len(hits) > 0 {
				text = strings.TrimSpace(line)
				if len(text) < len(src)/2 {
					text = strings.Clone(text)
				}
			}
			for _, column := range hits {
				out = append(out, refItem{p, lineNumber, column, text})
				if len(out) >= 500 {
					return out
				}
			}
			lineNumber++
		}
	}
	return out
}

// codePart 去掉一行里的注释部分:整行注释返回空,行尾的 `//` 注释截掉;`package x` 声明行也不算引用。
// 只是启发式(不认字符串里的 `//`),用于本地索引的引用计数,语言服务器在线时以它为准。
func codePart(ln string) string {
	t := strings.TrimSpace(ln)
	switch {
	case t == "", strings.HasPrefix(t, "//"), strings.HasPrefix(t, "/*"), strings.HasPrefix(t, "* "), t == "*", strings.HasPrefix(t, "# "), strings.HasPrefix(t, "package "):
		return ""
	}
	if i := strings.Index(ln, " //"); i >= 0 && !strings.Contains(ln[:i], `"`) && !strings.Contains(ln[:i], "`") {
		return ln[:i]
	}
	return ln
}

// showRefs 在底部面板的「引用」分段列出 word 的全部引用。
func (a *App) showRefs(word string) {
	d := a.ide
	if word == "" || symbols.IsKeyword(word) {
		a.toast = "把光标放在一个符号上再查找引用"
		return
	}
	refsLog.Info("查找引用", "word", word)
	local := func() {
		st := a.refsBeginSearch(word)
		if a.proj == "" {
			a.refsFinishLocal(st, a.refsDemoItems(word))
			return
		}
		st.loading = true
		index := d.indexSnapshot()
		a.bg("查找本地引用", func() func() {
			defer diag.SpanSlow("ide", "查找本地引用", 100*time.Millisecond)()
			items := index.findRefs(word)
			return func() {
				if a.ide == d && d.refs == st {
					a.refsFinishLocal(st, items)
				}
			}
		})
	}
	if tb := d.cur(); tb != nil && tb.st != nil && tb.buf != nil {
		// 先进入「正在查找」状态再发请求:后台任务无窗口(测试)时是同步执行的,
		// 要是请求返回后才开始新一轮查找,刚填好的结果会被清空。
		st := a.refsBeginSearch(word)
		st.loading = true
		if a.lspReferences(tb, tb.st.Cursor(), word, local) {
			return
		}
	}
	local()
}

// ───────── 编辑器钩子 ─────────

// attachEditor 给文件标签接上悬停 / 转到定义 / 补全 / 右键菜单(每个标签一次)。
func (a *App) attachEditor(tb *ideTab) {
	if tb.hooked || tb.st == nil {
		return
	}
	tb.hooked = true
	st := tb.st
	st.OnDefinition = func(off int) { a.goDefAt(tb, off) }
	st.OnHover = func(req editor.HoverRequest) { a.hoverAt(tb, req) }
	st.OnCompletion = func(req editor.CompletionRequest) { a.completeAt(tb, req) }
	st.ContextMenu = func(m *ui.Menu) { a.editorMenu(tb, m) }
}

// wordUnder 取 off 处的单词及其起止偏移。
func wordUnder(tb *ideTab, off int) (string, int, int) {
	return wordAtSnapshot(tb.buf.Snapshot(), off)
}

func wordAtSnapshot(text editor.Snapshot, offset int) (string, int, int) {
	const radius = 128
	offset = min(max(offset, 0), text.Len())
	base, limit := max(0, offset-radius), min(text.Len(), offset+radius)
	word, start, end := symbols.WordAt(text.Slice(base, limit), offset-base)
	if word == "" {
		return "", 0, 0
	}
	if start == 0 && base > 0 || base+end == limit && limit < text.Len() {
		line := text.LineOf(offset)
		base = text.LineStart(line)
		word, start, end = symbols.WordAt(text.Line(line), offset-base)
	}
	return word, base + start, base + end
}

// goDefAt 是 ⌘点击 / F12:跳到名字的定义;没有定义就提示。
func (a *App) goDefAt(tb *ideTab, off int) {
	if a.lspDefinition(tb, off, func() { a.goDefLocal(tb, off) }) {
		return
	}
	a.goDefLocal(tb, off)
}

// goDefLocal 用本地符号索引转到定义(没有语言服务器、服务器没答案时的退路)。
func (a *App) goDefLocal(tb *ideTab, off int) {
	w, _, _ := wordUnder(tb, off)
	if w == "" || symbols.IsKeyword(w) {
		return
	}
	index := a.ide.indexSnapshot()
	file, buf, ver := tb.path, tb.buf, tb.buf.Version()
	a.bg("查找本地定义", func() func() {
		defer diag.SpanSlow("ide", "查找本地定义", 100*time.Millisecond)()
		hit, ok := index.firstDef(w, file)
		return func() {
			if a.ide.cur() == tb && tb.path == file && tb.buf == buf && buf.Version() == ver {
				a.visitLocalDefinition(tb, off, w, hit, ok)
			}
		}
	})
}

func (a *App) visitLocalDefinition(tb *ideTab, off int, w string, hit defHit, ok bool) {
	if !ok {
		a.toast = "找不到「" + w + "」的定义"
		return
	}
	cur := tb.buf.Pos(off)
	if hit.path == tb.path && hit.sym.Line == cur.Line && cur.Col >= hit.sym.Col && cur.Col < hit.sym.Col+len(w) {
		a.showRefs(w)
		return
	}
	a.jumpTo(hit.path, hit.sym.Line, hit.sym.Col, hit.sym.Col+len(w))
}

// goDef 对当前光标处的单词转到定义。
func (a *App) goDef() {
	if tb := a.ide.cur(); tb != nil && tb.st != nil && tb.buf != nil {
		a.goDefAt(tb, tb.st.Cursor())
	}
}

// cursorWord 是光标处的单词。
func (a *App) cursorWord() string {
	if tb := a.ide.cur(); tb != nil && tb.st != nil && tb.buf != nil {
		w, _, _ := wordUnder(tb, tb.st.Cursor())
		return w
	}
	return ""
}

// docAbove 取声明上方连续的文档注释(/// 或 // 或 #),去掉注释符。
func docAbove(src string, line int) string {
	lines := strings.Split(src, "\n")
	var doc []string
	for i := line - 1; i >= 0 && len(doc) < 6; i-- {
		s := strings.TrimSpace(lines[i])
		switch {
		case strings.HasPrefix(s, "///"):
			s = strings.TrimSpace(strings.TrimPrefix(s, "///"))
		case strings.HasPrefix(s, "//"):
			s = strings.TrimSpace(strings.TrimPrefix(s, "//"))
		case strings.HasPrefix(s, "#") && !strings.HasPrefix(s, "#["):
			s = strings.TrimSpace(strings.TrimPrefix(s, "#"))
		default:
			i = -1
			continue
		}
		doc = append([]string{s}, doc...)
	}
	return strings.Join(doc, " ")
}

// hoverAt 悬停:有定义就给签名 + 文档 + 动作行。
func (a *App) hoverAt(tb *ideTab, req editor.HoverRequest) {
	tb.hoverSeq++
	if tb.definitionHover {
		return
	}
	w, s, e := wordUnder(tb, req.Offset)
	if w == "" || symbols.IsKeyword(w) {
		return
	}
	if a.lspHover(tb, req, s, e, func() { a.hoverLocal(tb, req, w, s, e) }) {
		return
	}
	a.hoverLocal(tb, req, w, s, e)
}

// hoverLocal 用本地符号索引悬停。
func (a *App) hoverLocal(tb *ideTab, req editor.HoverRequest, w string, s, e int) {
	index := a.ide.indexSnapshot()
	file, buf, ver, seq := tb.path, tb.buf, tb.buf.Version(), tb.hoverSeq
	a.bg("查找本地悬停信息", func() func() {
		defer diag.SpanSlow("ide", "查找本地悬停信息", 100*time.Millisecond)()
		h, found := index.firstDef(w, file)
		if !found {
			return nil
		}
		src, _ := index.fileText(h.path)
		doc := docAbove(src, h.sym.Line)
		refs := len(index.findRefs(w))
		return func() {
			if tb.hoverSeq == seq && tb.buf == buf && buf.Version() == ver && a.ide.fs == index.fs && tb.path == file && (a.ide.curOn(0) == tb || a.ide.curOn(1) == tb) {
				a.showLocalHover(tb, h, doc, refs, s, e)
			}
		}
	})
}

func (a *App) showLocalHover(tb *ideTab, h defHit, doc string, refs, s, e int) {
	t := a.tk
	tb.st.ShowHover(s, e, "", func(c *ui.Context) {
		ui.Column(c).Gap(6).Width(300).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				kit.Tag(c, h.sym.Kind, kit.KAc)
				ui.Text(c, h.sym.Name).FontWeight(500)
				ui.Text(c, path.Base(h.path)+":"+itoa(h.sym.Line+1)).FontSize(theme.FsMicro).TextColor(t.Tx4)
			})
			ui.Text(c, h.sym.Detail).Font(theme.CodeFont()).FontSize(theme.Px(11.5)).TextColor(t.Tx2)
			if doc != "" {
				ui.Text(c, doc).FontSize(theme.FsCap).TextColor(t.Tx2).LineHeight(1.5)
			}
			ui.Row(c).Gap(8).FontSize(theme.FsCap).TextColor(t.AcTx).Children(func() {
				ui.Text(c, "转到定义 F12")
				ui.Text(c, itoa(refs)+" 个引用").TextColor(t.Tx3)
			})
		})
	})
}

func symKind(k string) editor.CompletionKind {
	switch k {
	case "fn":
		return editor.CompletionFunction
	case "struct", "enum", "trait", "class", "type", "interface":
		return editor.CompletionType
	case "const":
		return editor.CompletionConstant
	case "mod":
		return editor.CompletionModule
	}
	return editor.CompletionText
}

func (a *App) canBack() bool { return a.ide.canBack() }

func (a *App) canForward() bool { return a.ide.canForward() }
