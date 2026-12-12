package app

import (
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/demo"
	"gode/internal/kit"
	"gode/internal/symbols"
	"gode/internal/theme"
)

// 代码区上的浮层:粘性滚动、定义预览、重命名与代码操作。

const (
	edGutter = 46.0 // 行号栏宽(编辑器的行号 + 折叠 + 改动条)
	edChar   = 7.2  // 12px 等宽字的字宽
	edLineH  = 20.0
	edTrackW = 10.0 // 编辑器自带滚动条轨道宽(常驻留位,迷你地图 / 标尺在它右边)
)

// ideOv 是代码区当前打开的浮层(同时只有一个)。
type ideOv struct {
	kind   string // peek / rename / acts
	word   string
	input  string
	peekP  string
	peekL  int
	peekSt *editor.State
	frames int
	hits   int // 重命名将更新的处数
	files  int
}

// findQuery 是编辑器查找条里当前的查询词与是否区分大小写。
func (t *ideTab) findQuery() (string, bool) {
	if t.fq == nil {
		return "", false
	}
	return *t.fq, t.fcs != nil && *t.fcs
}

// cursorXY 是光标行左下在代码区里的位置(用于定位浮层)。
func cursorXY(tb *ideTab, line, col int) (x, y float32) {
	y = float32(tb.st.LineTop(line)-tb.st.ScrollY()) + edLineH*edScale
	x = edGutterW(tb) + edTextPad + float32(col)*edChar*edScale
	return
}

// codeView 是代码区:编辑器 + 右侧迷你地图 + 浮层。
func (a *App) codeView(c *ui.Context, tb *ideTab) {
	if tb.restoring || tb.textLoad != nil {
		ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(8).Children(func() {
			kit.Spin(c, a.tk.Tx3)
			if tb.textLoad == nil {
				ui.Text(c, "正在恢复文件…").FontSize(theme.FsCap).TextColor(a.tk.Tx3)
			} else {
				ui.Text(c, "正在打开文件…").FontSize(theme.FsCap).TextColor(a.tk.Tx3)
				kit.Btn(c, "取消打开", kit.BtnOpt{Small: true}).OnClick(func() { a.askCloseEditorTab(tb) })
			}
		})
		return
	}
	st := tb.st
	st.Bindings = a.editorBindings
	st.Theme = a.editorTheme()
	a.syncBracketLang(tb) // 括号按深度染字色;适用时把 st.Theme 换成带括号色的那份
	st.Font = codeUIFont(12)
	st.LineHeight = 20.0 / 12.0
	st.NoScrollbars = false // 滚动条恢复:轨道在文字与迷你地图之间,滑块显隐按「滚动条」设置(始终显示 = KeepScrollbars)
	a.attachEditor(tb)
	if st.RenderFindBar == nil { // 记下查找词,迷你地图 / 标尺据此画命中刻度
		st.RenderFindBar = func(c *ui.Context, bar ui.Element, f *editor.FindBar) {
			tb.fq, tb.fcs = f.Query(), f.CaseSensitive()
			a.findBar(c, tb, bar.ZIndex(1), f)
		}
	}
	a.resolveSearchJump(tb)
	if r := tb.reveal; r != nil { // 搜索结果 / 跳转:先展开折叠再选中命中处
		tb.reveal = nil
		unfoldLineForNav(tb, r[0])
		p0 := editor.Pos{Line: r[0], Col: r[1]}
		st.Select(tb.buf.Offset(p0), tb.buf.Offset(editor.Pos{Line: r[0], Col: r[2]}))
	}
	st.OnInput = func(ev ui.InputEvent) bool {
		if a.completionInput(tb, ev) {
			return true
		}
		if a.edMcInput(tb, ev) {
			return true
		}
		if isMarkdownFile(tb.path) && a.mdSource(tb) && ev.Kind == ui.InputKeyDown && ev.Mods == ui.Cmd && ev.Key == ui.KeyV {
			return a.mdTryPasteImage(c, tb, nil, nil)
		}
		return false
	}
	if wait := a.decorate(tb); wait > 0 {
		c.After(wait)
	}
	a.syncDiffBase(tb)

	col := ui.Column(c).Grow(1).MinHeight(0)
	if ref, ok := ui.Drop[fileRef](col); ok && !ref.Dir {
		a.ide.openFile(ref.Path, false)
	}
	col.Children(func() {
		a.untitledBanner(c, tb)
		a.blockCmtBanner(c, tb)
		a.extmodBanner(c, tb)
		ui.Row(c).Grow(1).MinHeight(0).Clip().Children(func() { // 裁剪:编辑器画不出自己的矩形(拖动面板时落后一帧也不盖住底部面板)
			ev := a.editorWithDefinitionLink(c, tb)
			if a.focusEditor == tb {
				ev.Focus()
				a.focusEditor = nil
			}
			if h := ev.Bounds().H; h > 0 {
				a.ide.edViewH = h
			}
			if w := ev.Bounds().W; w > 0 { // 行末追溯提示按它算剩余宽度(blameRoom)
				a.ide.edViewW = w
			}
			ev.Children(func() {
				ui.Box(c).Key("code-inline-overlays").Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough().
					HandleInput(func(ui.InputEvent) bool { return false }).Children(func() {
					a.scopeOverlay(c, tb, ev)
					a.stickyScroll(c, tb)
				})
				a.completionOverlay(c, tb, ev)
			})
			if !a.wsNarrowMM() && a.prefs.Bool(pMinimap, true) {
				a.minimap(c, tb)
			}
		})
		a.codeLens(c, tb)
		a.blameGutterWrapHint(c, tb)
		a.blameGutterOverlay(c, tb)
		a.blameCardOverlay(c, tb)
		a.ovPanel(c, tb)
		a.gotoLineStrip(c, tb)
	})
	a.mcSync(tb)
}

// wsNarrowMM 工作区中档(520–599)起隐藏迷你地图。
func (a *App) wsNarrowMM() bool {
	width := a.editorWidth()
	return width > 0 && width < 600
}

const (
	wordHighlightLimit = 300
	minimapMarkLines   = 5000
)

type wordHighlights struct {
	source  *editor.Buffer
	version uint64
	cursor  int
	word    string
	starts  []int
	lines   []int
}

func (tab *ideTab) currentWordHighlights() *wordHighlights {
	marks := &tab.wordMarks
	selection := tab.st.Selection()
	cursor := selection.Head
	if selection.Anchor != cursor {
		cursor = -1
	}
	text := tab.buf.Snapshot()
	sameText := marks.source == tab.buf && marks.version == text.Version()
	if sameText && marks.cursor == cursor {
		return marks
	}
	word := ""
	if cursor >= 0 {
		word, _, _ = wordAtSnapshot(text, cursor)
		if len(word) < 2 || symbols.IsKeyword(word) {
			word = ""
		}
	}
	if sameText && marks.word == word {
		marks.cursor = cursor
		return marks
	}
	*marks = wordHighlights{source: tab.buf, version: text.Version(), cursor: cursor, word: strings.Clone(word)}
	if word != "" {
		marks.collect(text)
	}
	return marks
}

func (marks *wordHighlights) collect(text editor.Snapshot) {
	line, offset, matched := 0, 0, 0
	lastLine := min(text.LineCount(), minimapMarkLines) - 1
	lastHit := -1
	finishWord := func(end int) {
		if matched == len(marks.word) {
			if len(marks.starts) < wordHighlightLimit {
				marks.starts = append(marks.starts, end-matched)
			}
			if line <= lastLine && line != lastHit {
				marks.lines = append(marks.lines, line)
				lastHit = line
			}
		}
		matched = 0
	}
	text.Chunks(0, text.Len(), func(chunk string) bool {
		for index := range len(chunk) {
			char := chunk[index]
			if symbols.IsWordByte(char) {
				if matched >= 0 && matched < len(marks.word) && char == marks.word[matched] {
					matched++
				} else {
					matched = -1
				}
				continue
			}
			finishWord(offset + index)
			if char == '\n' {
				line++
			}
			if len(marks.starts) == wordHighlightLimit && (line > lastLine || lastHit == lastLine) {
				return false
			}
		}
		offset += len(chunk)
		return true
	})
	finishWord(text.Len())
}

// decorate 应用同词高亮、范围背景和演示诊断。
func (a *App) decorate(tb *ideTab) time.Duration {
	t := a.tk
	st := tb.st
	marks := tb.currentWordHighlights()
	tbs := st.TextBackgrounds[:0]
	color := t.Info.Alpha(.18)
	for _, start := range marks.starts {
		tbs = append(tbs, editor.TextBackground{Start: start, End: start + len(marks.word), Color: color})
	}
	tbs = a.appendSearchHighlight(tb, tbs)
	var lbs []editor.LineBackground
	if bg := a.scopeLineBackgrounds(tb); len(bg) > 0 {
		lbs = append(lbs, bg...)
	}
	st.LineBackgrounds = lbs
	// 演示:问题面板里的三条诊断同时画成编辑器里的波浪线
	if a.runDemo && !tb.diagSet {
		tb.diagSet = true
		var ds []editor.Diagnostic
		for _, p := range demo.Problems() {
			if p.Path != tb.path && path.Base(p.Path) != path.Base(tb.path) {
				continue
			}
			ln := tb.buf.Line(p.Line - 1)
			col := -1
			if h := symbols.WordHits(ln, p.Word); len(h) > 0 {
				col = h[0]
			}
			if col < 0 {
				col = len(ln) - len(strings.TrimLeft(ln, " \t"))
			}
			end := col + len(p.Word)
			if end > len(ln) {
				end = len(ln)
			}
			base := tb.buf.Offset(editor.Pos{Line: p.Line - 1, Col: col})
			ds = append(ds, editor.Diagnostic{Start: base, End: base + (end - col), Severity: demoProbSeverity(p.Level), Message: p.Msg, Source: p.Source})
		}
		st.SetDiagnostics(tb.buf.Version(), ds)
	}
	st.TextBackgrounds = tbs
	a.applyEditorPrefs(tb)
	var wait time.Duration
	if a.proj != "" {
		wait = a.lspTick(tb)
	}
	a.blameInlay(tb)
	return wait
}

// ───────── 粘性滚动 ─────────

// stickyScroll 滚进长函数后,把所属的 impl / fn 头固定在顶部,点击回到该行。
func (a *App) stickyScroll(c *ui.Context, tb *ideTab) {
	t := a.tk
	first, _ := tb.st.VisibleLines()
	if first <= 0 {
		return
	}
	syms := a.ide.fileSyms(tb.path)
	var rows []symbols.Symbol
	for _, k := range symbols.Enclosing(syms, first) {
		if syms[k].Line < first && syms[k].Kind != "h" {
			rows = append(rows, syms[k])
		}
	}
	if len(rows) == 0 {
		return
	}
	if len(rows) > 2 {
		rows = rows[len(rows)-2:]
	}
	ui.Column(c).Key("sticky").Absolute().Left(0).Right(edTrackW+6).Top(0).Background(t.Raised).BorderWidth(0, 0, 1, 0).BorderColor(t.Bd2).Children(func() {
		for _, s := range rows {
			r := ui.ButtonBase(c).Key("st-" + itoa(s.Line)).Height(theme.Px(22)).PaddingStart(edGutter).PaddingEnd(8).Justify(ui.Start).AlignItems(ui.Center).Gap(4).
				Cursor(ui.CursorPointer).TextColor(t.Tx2)
			if r.Hovered() {
				r.Background(t.Fill1)
			}
			if r.Clicked() {
				a.jumpTo(tb.path, s.Line, s.Col, s.Col)
			}
			r.Children(func() {
				if a.scopeOn() {
					a.scopeStickyBar(c, s)
				}
				ui.Text(c, s.Detail).Font(theme.CodeFont()).FontSize(theme.Px(12)).SingleLine()
			})
		}
	})
}

func (a *App) closeOv() { a.ide.ov = ideOv{} }

// openPeek ⌥F12:在原地内嵌一个只读小编辑器看定义。
func (a *App) openPeek() {
	tb := a.ide.cur()
	if tb == nil || tb.st == nil || tb.buf == nil {
		return
	}
	w, _, _ := wordUnder(tb, tb.st.Cursor())
	if w == "" || symbols.IsKeyword(w) {
		return
	}
	defs := a.ide.findDefs(w, tb.path)
	if len(defs) == 0 {
		a.toast = "找不到「" + w + "」的定义"
		return
	}
	h := defs[0]
	src, _ := a.ide.fileText(h.path)
	buf := editor.NewBuffer(src)
	buf.SetLanguage(editor.LanguageFor(path.Base(h.path)))
	a.ide.ov = ideOv{kind: "peek", word: w, peekP: h.path, peekL: h.sym.Line,
		peekSt: &editor.State{Buffer: buf, ReadOnly: true, NoScrollbars: true, NoFolding: true, NoActiveLine: true}}
}

// openRename F2:原地输入新名字。
func (a *App) openRename() {
	tb := a.ide.cur()
	if tb == nil || tb.st == nil || tb.buf == nil || tb.diskRO {
		return
	}
	w, _, _ := wordUnder(tb, tb.st.Cursor())
	if w == "" || symbols.IsKeyword(w) {
		a.toast = "把光标放在要重命名的符号上"
		return
	}
	refs := a.ide.findRefs(w)
	seen := map[string]bool{}
	for _, r := range refs {
		seen[r.path] = true
	}
	a.ide.ov = ideOv{kind: "rename", word: w, input: w, hits: len(refs), files: len(seen)}
}

// applyRename 把整词 word 在项目里全部换成 to:已打开的文件改缓冲区(可撤销),其余直接写盘。
func (a *App) applyRename(word, to string) {
	d := a.ide
	if to == "" || to == word || strings.ContainsAny(to, " \t\n") {
		a.closeOv()
		return
	}
	if tb := d.cur(); tb != nil && tb.st != nil && tb.buf != nil {
		if a.lspRename(tb, tb.st.Cursor(), word, to, func() { a.renameLocal(word, to) }) {
			a.closeOv()
			return
		}
	}
	a.renameLocal(word, to)
}

// renameLocal 用本地符号索引重命名(没有语言服务器 / 服务器拒绝时)。
func (a *App) renameLocal(word, to string) {
	d := a.ide
	n := 0
	for _, p := range d.codeFiles() {
		src, ok := d.fileText(p)
		if !ok || !strings.Contains(src, word) {
			continue
		}
		var b strings.Builder
		changed := 0
		for i, ln := range strings.Split(src, "\n") {
			if i > 0 {
				b.WriteByte('\n')
			}
			prev := 0
			for _, c := range symbols.WordHits(ln, word) {
				b.WriteString(ln[prev:c])
				b.WriteString(to)
				prev = c + len(word)
				changed++
			}
			b.WriteString(ln[prev:])
		}
		if changed == 0 {
			continue
		}
		n += changed
		if tb := d.tab(p); tb != nil && tb.buf != nil {
			tb.buf.Set(b.String())
		} else if err := d.fs.Write(p, b.String()); err != nil {
			a.toast = "写入 " + p + " 失败"
			continue
		}
	}
	d.invalidate()
	a.closeOv()
	a.toast = "已重命名 " + itoa(n) + " 处:" + word + " → " + to
}

// openActs ⌘.:代码操作菜单。
func (a *App) openActs() {
	if tb := a.ide.cur(); tb != nil && tb.st != nil {
		a.ide.ov = ideOv{kind: "acts", word: a.cursorWord()}
		a.refreshCodeActions(tb)
	}
}

// ovPanel 画当前浮层(没有则不画)。
func (a *App) ovPanel(c *ui.Context, tb *ideTab) {
	ov := &a.ide.ov
	if ov.kind == "" {
		return
	}
	t := a.tk
	p := tb.st.Selection()
	pos := tb.buf.Pos(p.Head)
	x, y := cursorXY(tb, pos.Line, pos.Col)
	if x > 240 {
		x = 240
	}
	panel := func(key string, w float32) ui.Element {
		el := ui.Column(c).Key(key).Absolute().Left(x).Top(y+4).Width(w).Background(t.Raised).Radius(t.RLg()).Border(1, t.Bd1).Padding(4).Gap(2)
		for _, s := range t.Shadow2() {
			el.Shadow(s.X, s.Y, s.Blur, s.Spread, s.Color)
		}
		kit.Float(el) // 流光:重命名 / 代码操作等编辑器浮层是玻璃
		return el
	}
	esc := func(in ui.Element) { in.OnShortcut(0, ui.KeyEscape, a.closeOv) }
	switch ov.kind {
	case "rename":
		panel("ov-rename", 280).Children(func() {
			ui.Text(c, "重命名符号").FontSize(theme.FsMicro).TextColor(t.Tx4).FontWeight(500).Margin(2, 6)
			in := ui.TextInputBase(c.Key("ov-ren-in"), &ov.input).Height(theme.Px(28)).PaddingX(8).Radius(t.RSm()).Background(t.Fill1).Border(1, t.Ac).
				Font(theme.CodeFont()).FontSize(theme.Px(12)).AutoFocus()
			in.OnSubmit(func() { a.applyRename(ov.word, strings.TrimSpace(ov.input)) })
			esc(in)
			ui.Text(c, "将更新 "+itoa(ov.hits)+" 处引用("+itoa(ov.files)+" 个文件) · ⏎ 应用 · Esc 取消").
				FontSize(theme.FsMicro).TextColor(t.Tx3).Margin(2, 6, 3, 6)
		})
	case "acts":
		panel("ov-acts", 260).Children(func() {
			ui.Text(c, "代码操作").FontSize(theme.FsMicro).TextColor(t.Tx4).FontWeight(500).Margin(2, 6)
			word := ov.word
			item := func(key, icon, text, keys string, run func()) {
				b := a.mi(c, key, icon, text, keys, false)
				if b.Clicked() {
					a.closeOv()
					run()
				}
			}
			if word != "" && !symbols.IsKeyword(word) {
				item("def", "arrow", "转到定义", "F12", a.goDef)
				item("ref", "search", "查找所有引用", "⇧F12", func() { a.showRefs(word) })
				item("ren", "edit", "重命名「"+word+"」", "F2", a.openRename)
			}
			for i, act := range a.codeActs {
				idx := i
				item("lsp"+itoa(i), "wrench", act.Title, "", func() { a.applyCodeAction(idx) })
			}
		})
	case "peek":
		a.peekPanel(c, tb, y)
	}
}

// peekPanel 预览定义:光标行下方内嵌一个只读小编辑器。
func (a *App) peekPanel(c *ui.Context, tb *ideTab, y float32) {
	t := a.tk
	ov := &a.ide.ov
	if ov.frames < 3 { // 前几帧等视口量出来再滚到定义行
		ov.peekSt.ScrollTo(max(ov.peekL-1, 0))
		ov.frames++
		c.Invalidate()
	}
	ov.peekSt.Theme = a.editorTheme()
	ov.peekSt.Font = codeUIFont(12)
	ov.peekSt.LineHeight = 20.0 / 12.0
	el := ui.Column(c).Key("ov-peek").Absolute().Left(16).Right(a.mmWidth()+mmRulW+edTrackW+14).Top(y+4).Height(180).Background(t.BG).Radius(t.RLg()).Border(1, t.Ac).Clip()
	for _, s := range t.Shadow2() {
		el.Shadow(s.X, s.Y, s.Blur, s.Spread, s.Color)
	}
	el.Children(func() {
		ui.Row(c).Height(theme.Px(26)).Shrink(0).PaddingX(10).Gap(6).AlignItems(ui.Center).Background(t.AcSoft).FontSize(theme.FsCap).Children(func() {
			a.fileIc(c, path.Base(ov.peekP))
			ui.Text(c, "定义 · "+ov.peekP+":"+itoa(ov.peekL+1)).FontWeight(600).TextColor(t.AcTx)
			ui.Spacer(c).Grow(1)
			ui.Text(c, "⌥⏎ 在编辑器中打开").TextColor(t.Tx3)
			kit.Ib(c, "x", kit.IbOpt{Small: true}).OnClick(a.closeOv)
		})
		ui.Row(c).Grow(1).MinHeight(0).Children(func() {
			ed := editor.View(c.Key("peek-ed"), ov.peekSt).Grow(1).MinWidth(0).FillHeight()
			ed.OnShortcut(0, ui.KeyEscape, a.closeOv)
		})
	})
	if c.Shortcut(ui.Alt, ui.KeyEnter) {
		p, l := ov.peekP, ov.peekL
		a.closeOv()
		a.jumpTo(p, l, 0, 0)
	}
}

// editorShortcuts 处理当前文件的编辑与导航快捷键。
func (a *App) editorShortcuts(c *ui.Context) bool {
	if a.fileTreeKeysActive(c) && a.ide.sel != "" && c.Shortcut(0, ui.KeyF2) {
		a.beginRenameFile(a.ide.sel)
		return true
	}
	tb := a.ide.cur()
	z := &a.ide.cz
	if z.focusKnown && z.focus == zoneEditor {
		a.filesFocus = false
	}
	if a.screen != ScreenWork || tb == nil || tb.st == nil || z.focusKnown && z.focus != zoneEditor || a.visibleTerminal(a.termFocusWithin) {
		if a.ide.ov.kind != "" && c.Shortcut(0, ui.KeyEscape) {
			a.closeOv()
			return true
		}
		return false
	}
	switch {
	case a.shortcutHit(c, "goDef"):
		a.goDef()
	case a.shortcutHit(c, "findRefs"):
		a.showRefs(a.cursorWord())
	case c.Shortcut(ui.Alt, ui.KeyF12):
		a.openPeek()
	case c.Shortcut(0, ui.KeyF2):
		if a.filesFocus && a.ide.sel != "" {
			a.beginRenameFile(a.ide.sel)
		} else {
			a.openRename()
		}
	case a.shortcutHit(c, "format"):
		a.formatDoc()
	case c.Shortcut(ui.Cmd, ui.KeyEqual), c.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual):
		a.setEditorFont(a.prefs.Int(pEdFont, edFontDefault) + 1)
	case c.Shortcut(ui.Cmd, ui.KeyMinus):
		a.setEditorFont(a.prefs.Int(pEdFont, edFontDefault) - 1)
	case c.Shortcut(ui.Cmd, ui.Key0):
		a.resetEditorFont()
	case a.shortcutHit(c, "wrap"):
		a.toggleWrap()
	case a.shortcutHit(c, "codeAction"):
		a.openActs()
	case c.Shortcut(ui.Ctrl, ui.KeyMinus):
		a.navGo(-1)
	case c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyMinus):
		a.navGo(1)
	case a.shortcutHit(c, "gotoLine"):
		a.openGotoLine()
	case a.shortcutHit(c, "blockComment"):
		a.toggleBlockComment()
	case a.ide.gotoLn.open && c.Shortcut(0, ui.KeyEscape):
		a.closeGotoLine()
	case a.ide.ov.kind != "" && c.Shortcut(0, ui.KeyEscape):
		a.closeOv()
	default:
		return false
	}
	return true
}

func demoProbSeverity(level string) editor.Severity {
	switch level {
	case "err":
		return editor.SeverityError
	case "info":
		return editor.SeverityInfo
	case "hint":
		return editor.SeverityHint
	default:
		return editor.SeverityWarning
	}
}
