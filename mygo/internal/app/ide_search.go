package app

import (
	"context"
	"crypto/sha256"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/search"
	"gode/internal/theme"
	"gode/internal/workspace"
)

// 项目内搜索(对标 VS Code「搜索」,⌘⇧F):内核在 internal/search,走 workspace.FS 所以演示 / 真实通用。
// 输入后 300 ms 防抖自动搜,新搜索取消旧搜索并只采纳最新一次;结果按文件分组、虚拟滚动;
// 替换只改列出的匹配(被忽略的不动);点击匹配在预览标签里打开并选中命中处。

type searchState struct {
	query, repl, inc, exc   string
	scope                   string // 多根:只在这个文件夹里搜(空 = 全部文件夹)
	cs, word, re, pc        bool   // 区分大小写 / 全词 / 正则 / 保留大小写
	showRepl, showGlobs     bool
	gen                     int
	running                 bool
	res                     search.Result
	err                     string
	done                    bool // 至少搜过一次
	sig                     string
	folded                  map[string]bool
	ignored                 map[searchPosition][sha256.Size]byte
	selMatch                string // 最近点开的匹配(mkey),行显示选中外观
	markSeq                 uint64
	mark                    searchJump
	demoJump                bool
	demoReplace             string
	replaceTask             *searchReplaceTask
	replaceReport           string
	list                    ui.ListState
	listH                   float32 // 结果列表视口高(上一帧);落下动效要靠它才知道哪些行在视野里
	rows                    []srow
	cancel                  context.CancelFunc
	focusNext               bool // 打开面板后把焦点给搜索框
	composing               bool
	returnPane              int8
	returnZone              closeZone
	includeIgnored          bool
	openedOnly              bool
	preview                 search.Replacer
	previewSig, previewRepl string
	previewCase             bool
	catalog                 searchCatalog
}

// srow 是拍平后的一行:文件行或匹配行。
type srow struct {
	file  *search.FileResult
	match *search.Match
	n     int // 文件行:显示的匹配数
}

type searchMatch = search.Match

func mkey(m search.Match) string { return m.Path + ":" + itoa(m.Line) + ":" + itoa(m.Col) }

type searchPosition struct {
	path      string
	line, col int
}

func positionOf(match search.Match) searchPosition {
	return searchPosition{path: match.Path, line: match.Line, col: match.Col}
}

func (s *searchState) isIgnored(match search.Match) bool {
	_, found := s.ignored[positionOf(match)]
	return found
}

func (state *searchState) toggleIgnored(match search.Match) {
	if state.running || state.replaceTask != nil {
		return
	}
	key := positionOf(match)
	for _, file := range state.res.Files {
		if file.Path == match.Path && slices.Contains(file.Matches, match) {
			if state.isIgnored(match) {
				delete(state.ignored, key)
			} else {
				if state.ignored == nil {
					state.ignored = make(map[searchPosition][sha256.Size]byte)
				}
				state.ignored[key] = file.Digest
			}
			state.rows = state.flatten()
			return
		}
	}
}

func (s *searchState) retainIgnored() {
	if len(s.ignored) == 0 {
		return
	}
	kept := make(map[searchPosition][sha256.Size]byte, len(s.ignored))
	for _, file := range s.res.Files {
		for _, match := range file.Matches {
			key := positionOf(match)
			if digest, ok := s.ignored[key]; ok && digest == file.Digest {
				kept[key] = digest
			}
		}
	}
	s.ignored = kept
}

func (s *searchState) q() search.Query {
	return search.Query{Text: s.query, Case: s.cs, Word: s.word, Regex: s.re, Include: s.inc, Exclude: s.exc, PreserveCase: s.pc, NoIgnore: s.includeIgnored}
}

// flatten 把结果拍平成行(折叠的文件只留文件行),忽略的匹配不计入文件计数。
func (s *searchState) flatten() []srow {
	var rows []srow
	for i := range s.res.Files {
		f := &s.res.Files[i]
		n := 0
		for _, m := range f.Matches {
			if !s.isIgnored(m) {
				n++
			}
		}
		rows = append(rows, srow{file: f, n: n})
		if s.folded[f.Path] {
			continue
		}
		for j := range f.Matches {
			rows = append(rows, srow{match: &f.Matches[j]})
		}
	}
	return rows
}

// OpenSearch 打开左栏「搜索」(⌘⇧F),有选区就预填。
func (a *App) OpenSearch() {
	a.rememberSearchFocus()
	a.screen = ScreenWork
	a.nav = "search"
	a.sideOpen = true
	a.sr.focusNext = true
}

// focusSearchOnEnter 切到「搜索」分段时把焦点交给搜索框(与 ⌘⇧F 一致),其余分段不动。
func (a *App) focusSearchOnEnter(id string) {
	if id == "search" {
		a.rememberSearchFocus()
		a.sr.focusNext = true
	} else {
		a.sr.includeIgnored = false
	}
}

func (a *App) rememberSearchFocus() {
	if a.ide == nil {
		return
	}
	a.sr.returnPane, a.sr.returnZone = a.ide.paneSel, zoneEditor
	if tp := a.termFocusWithin; a.visibleTerminal(tp) {
		a.sr.returnZone = zonePanel
		if tp.rightID != 0 {
			a.sr.returnZone = zoneRightPanel
		}
	}
}

func (a *App) returnFromSearch() {
	if a.useSideDrawer() {
		a.sideOpen = false
	}
	switch a.sr.returnZone {
	case zoneRightPanel:
		if tp := a.ide.rightTerm; a.visibleTerminal(tp) {
			tp.focusIt = true
			return
		}
	case zonePanel:
		if len(a.ide.tps) > 0 && a.visibleTerminal(a.ide.tpc()) {
			tp := a.ide.tpc()
			tp.focusIt = true
			return
		}
	}
	pane := a.sr.returnPane
	if a.ide.splitDir == 0 {
		pane = 0
	}
	a.ide.paneSel = pane
	a.focusEditor = a.ide.curOn(pane)
}

// SetSearch 直接设置查询(测试 / 截图用)并立即搜索。
func (a *App) SetSearch(query string, replace string, showRepl bool) {
	a.sr.query, a.sr.repl, a.sr.showRepl = query, replace, showRepl
	a.runSearch(true)
}

// searchFS 搜索用的文件系统:多根且限定了文件夹范围时只含那一个根(路径前缀不变)。
func (a *App) searchFS() workspace.FS {
	if m, ok := workspace.Unwrap(a.ide.fs).(*workspace.Multi); ok && a.sr.scope != "" {
		for i, r := range m.Roots() {
			if r.Name == a.sr.scope {
				return m.Only(i)
			}
		}
		a.sr.scope = "" // 文件夹已不在工作区里
	}
	return a.ide.fs
}

// scopeIdx 范围对应的 a.repos 序号(-1 = 全部文件夹)。
func (a *App) scopeIdx() int {
	for i, e := range a.repos {
		if e.name == a.sr.scope {
			return i
		}
	}
	return -1
}

// setSearchScope 限定(或清除)搜索的文件夹范围并重搜。
func (a *App) setSearchScope(name string) {
	a.sr.scope = name
	log.Info("搜索范围", "folder", name)
}

// searchTick 每帧调用:查询或选项变了就安排一次搜索。
func (a *App) searchTick() {
	s := &a.sr
	sig := s.signature()
	if sig == s.sig {
		return
	}
	a.runSearch(false)
}

func (s *searchState) signature() string {
	return strings.Join([]string{s.query, s.scope, s.inc, s.exc, b2s(s.cs), b2s(s.word), b2s(s.re), b2s(s.includeIgnored), b2s(s.openedOnly)}, "\x00")
}

func b2s(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// runSearch 取消旧搜索并开新的;immediate 为真时不防抖(测试、手动刷新),且无窗口时同步执行。
func (a *App) runSearch(immediate bool) {
	a.searchProject(immediate, false)
}

func (a *App) searchProject(immediate, verifyDisk bool) {
	s := &a.sr
	fs := a.searchFS()
	if signature := s.signature(); s.sig != signature {
		s.sig = signature
		clear(s.ignored)
		s.replaceReport = ""
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.gen++
	s.mark = searchJump{}
	gen := s.gen
	demoReplace := s.demoReplace
	s.demoReplace = ""
	if strings.TrimSpace(s.query) == "" {
		s.res, s.err, s.running, s.done, s.rows = search.Result{}, "", false, false, nil
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.running = true
	s.res, s.rows, s.err = search.Result{}, nil, ""
	q := s.q()
	scope, epoch, roots := s.scope, a.ide.filesEpoch, a.searchRoots()
	catalog := s.catalog
	openedOnly := s.openedOnly
	var paths []string
	drafts := make(map[string]editor.Snapshot)
	for _, tab := range a.ide.openEditorTabList() {
		name := tab.path
		if workspace.IsExternalPath(name) {
			var local bool
			name, local = a.lspPaths().resolve(name)
			if !local {
				continue
			}
		}
		if tab.buf == nil || scope != "" && !strings.HasPrefix(name, scope+"/") {
			continue
		}
		if openedOnly {
			paths = append(paths, name)
		}
		if !verifyDisk && tab.dirty() {
			drafts[name] = tab.buf.Snapshot()
		}
	}
	if len(drafts) > 0 {
		q.OpenText = func(name string) (string, bool) {
			snap, ok := drafts[name]
			if !ok {
				return "", false
			}
			if snap.Len() > search.MaxFile {
				return "", true
			}
			return snap.String(), true
		}
	}
	if a.win != nil {
		var last time.Time
		q.Progress = func(partial search.Result) {
			if time.Since(last) < 120*time.Millisecond || ctx.Err() != nil {
				return
			}
			last = time.Now()
			partial.Files = slices.Clip(partial.Files)
			a.onUI(func() {
				if s.gen == gen && s.running && ctx.Err() == nil {
					s.res = partial
					s.rows = s.flatten()
				}
			})
		}
	}
	a.bg("项目搜索", func() func() {
		if !immediate {
			select {
			case <-time.After(300 * time.Millisecond):
			case <-ctx.Done():
				return nil
			}
		}
		end := diag.SpanSlow("search", "项目搜索", 400*time.Millisecond)
		res, err := search.RunWithCatalog(ctx, fs, q, func(keep workspace.EntryFilter) ([]string, bool) {
			if openedOnly {
				return openedSearchFiles(ctx, paths, q.NoIgnore, roots, keep), false
			}
			if catalog.files == nil || catalog.scope != scope || catalog.ignored != q.NoIgnore || catalog.epoch != epoch ||
				catalog.include != q.Include || catalog.exclude != q.Exclude {
				catalog = searchCatalog{scope: scope, ignored: q.NoIgnore, epoch: epoch, include: q.Include, exclude: q.Exclude}
				catalog.files, catalog.capped = collectSearchCatalog(ctx, fs, 30000, q.NoIgnore, roots, keep)
			}
			return catalog.files, catalog.capped
		})
		end()
		return func() {
			defer cancel()
			if gen != a.sr.gen { // 只采纳最新一次
				return
			}
			a.sr.running, a.sr.done = false, true
			if ctx.Err() == nil && a.ide.filesEpoch == epoch {
				a.sr.catalog = catalog
			}
			if err != nil && ctx.Err() == nil {
				a.sr.err, a.sr.res = err.Error(), search.Result{}
			} else {
				a.sr.err, a.sr.res = "", res
			}
			a.sr.retainIgnored()
			a.sr.rows = a.sr.flatten()
			if a.sr.demoJump && len(res.Files) > 0 {
				a.sr.demoJump = false
				a.openSearchMatch(res.Files[0].Matches[0], false)
			}
			if demoReplace != "" && err == nil && ctx.Err() == nil {
				a.showDemoReplacement(demoReplace)
			}
			log.Debug("搜索完成", "files", len(res.Files), "total", res.Total)
		}
	})
}

// replaceOne 替换搜索列表里当前选中的一处匹配(⏎)。
func (a *App) replaceOne() {
	s := &a.sr
	if s.list.Selected == nil {
		return
	}
	sel := *s.list.Selected
	if sel < 0 || sel >= len(s.rows) {
		return
	}
	row := s.rows[sel]
	if row.match == nil {
		return
	}
	a.prepareSearchReplace(row.match)
}

// replaceAll 替换列出的匹配并重搜。
func (a *App) replaceAll() {
	a.prepareSearchReplace(nil)
}

// ───────── 视图 ─────────

func (a *App) searchView(c *ui.Context) {
	t := a.tk
	s := &a.sr
	s.composing = false
	if s.folded == nil {
		s.folded = map[string]bool{}
	}
	a.searchTick()
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		// 输入区
		ui.Column(c).Gap(4).Padding(0, 2, 6, 2).Shrink(0).Children(func() {
			ui.Row(c).Gap(2).AlignItems(ui.Start).Children(func() {
				chev := ui.ButtonBase(c).Key("sr-chev").Size(14, 26).Justify(ui.Center).AlignItems(ui.Center).TextColor(t.Tx3).Cursor(ui.CursorPointer)
				chev.OnClick(func() { s.showRepl = !s.showRepl })
				chev.Children(func() { kit.Ic(c, map[bool]string{true: "chevD", false: "chevR"}[s.showRepl], kit.S12) })
				_ = a.searchBox(c, "sr-q", "search", &s.query, "搜索", func() {
					a.toggleBtn(c, "Aa", &s.cs, "区分大小写 ⌥⌘C")
					a.toggleBtn(c, "ab", &s.word, "全词匹配 ⌥⌘W")
					a.toggleBtn(c, ".*", &s.re, "正则 ⌥⌘R")
				}, s.focusNext)
				s.focusNext = false
			})
			if s.showRepl {
				ui.Row(c).Gap(2).AlignItems(ui.Start).Children(func() {
					ui.Box(c).Width(14).Shrink(0)
					box := a.searchBox(c, "sr-r", "swap", &s.repl, "替换", func() {
						a.toggleBtn(c, "AB", &s.pc, "保留大小写 ⌥⌘P")
						tip := "预览替换"
						if s.res.Truncated {
							tip = "替换已列出的命中"
						}
						kit.Ib(c, "check", kit.IbOpt{Small: true, Tip: tip, Disabled: s.running || s.replaceTask != nil || s.res.Total <= len(s.ignored)}).OnClick(a.replaceAll)
					}, false)
					if !box.Composing() {
						box.OnSubmit(a.replaceOne)
					}
				})
			}
			if a.multiRoot() { // 多根工作区单独显示文件夹范围。
				ui.Row(c).Gap(6).PaddingStart(16).AlignItems(ui.Center).Children(func() {
					a.folderPicker(c, "search-scope", a.scopeIdx(), "范围:全部文件夹", false, func(i int) {
						if i < 0 {
							a.setSearchScope("")
						} else {
							a.setSearchScope(a.repos[i].name)
						}
					})
					if s.scope != "" {
						kit.Ib(c, "x", kit.IbOpt{Small: true, Tip: "清除范围"}).OnClick(func() { a.setSearchScope("") })
					}
				})
			}
			ui.Row(c).Gap(6).PaddingStart(16).AlignItems(ui.Center).FontSize(theme.FsCap).TextColor(t.Tx3).Children(func() {
				if s.showRepl {
					ui.Text(c, "仅替换列出的匹配").Grow(1).SingleLine().MinWidth(0)
				} else {
					ui.Spacer(c).Grow(1)
				}
				tip := "搜索详细信息"
				if s.includeIgnored {
					tip = "搜索详细信息（已包含忽略文件）"
				}
				kit.Ib(c.Key("sr-details"), "more", kit.IbOpt{Small: true, On: s.showGlobs || s.includeIgnored, Toggle: s.includeIgnored, Tip: tip}).
					Shrink(0).Role(ui.RoleDisclosure).Expanded(s.showGlobs).OnClick(func() { s.showGlobs = !s.showGlobs })
			})
			if s.showGlobs {
				ui.Column(c).PaddingStart(16).Gap(4).FontSize(theme.FsCap).TextColor(t.Tx3).Children(func() {
					ui.Text(c, "要包含的文件").SingleLine()
					ui.Row(c).Children(func() {
						a.searchBox(c, "sr-inc", "", &s.inc, "如 src/**, *.rs", nil, false).Label("要包含的文件")
					})
					ui.Text(c, "要排除的文件").SingleLine()
					ui.Row(c).Children(func() {
						a.searchBox(c, "sr-exc", "", &s.exc, "如 vendor/**", func() {
							ignoreRulesToggle(c.Key("sr-ignore-rules"), &s.includeIgnored)
						}, false).Label("要排除的文件")
					})
				})
			}
			opt := kit.BtnOpt{Small: true, Variant: kit.BtnGhost}
			if s.openedOnly {
				opt.Icon = "check"
			}
			kit.Btn(c.Key("sr-only-open"), "仅已打开的文件", opt).Role(ui.RoleToggleButton).Checked(s.openedOnly).OnClick(func() { s.openedOnly = !s.openedOnly })
		})
		a.searchReplaceFeedback(c)
		// 摘要行
		if s.done || s.running || s.err != "" {
			ui.Row(c).Padding(0, 8, 4, 8).Gap(2).AlignItems(ui.Center).FontSize(theme.FsCap).TextColor(t.Tx3).Shrink(0).Children(func() {
				ui.Text(c, a.searchSummary()).Grow(1).SingleLine().MinWidth(0)
				kit.Ib(c, "refresh", kit.IbOpt{Small: true, Tip: "重新搜索"}).OnClick(func() {
					s.catalog = searchCatalog{}
					a.runSearch(true)
				})
				kit.Ib(c, "x", kit.IbOpt{Small: true, Tip: "清除结果"}).OnClick(func() { s.query, s.sig = "", ""; a.runSearch(true) })
			})
		}
		if s.err != "" {
			ui.Text(c, s.err).FontSize(theme.FsCap).TextColor(t.Err).Padding(0, 8).Shrink(0)
		}
		if len(s.rows) > 0 {
			list := ui.List(c, &s.list, len(s.rows), func(i int) {
				if i < len(s.rows) { // 菜单里「折叠 / 忽略」会在本帧中途重排 rows
					a.searchRow(c, s.rows[i], i)
				}
			}).Grow(1).MinHeight(0)
			sideScrollEdge(c, list)
			if b := list.Bounds(); b.H > 0 {
				s.listH = b.H
			}
		} else if s.running {
			ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, "搜索中…").TextColor(t.Tx3)
			})
		} else if strings.TrimSpace(s.query) == "" {
			ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, "输入关键字开始搜索").TextColor(t.Tx4)
				ui.Text(c, "支持 Aa / ab / .* 与包含·排除 glob").FontSize(theme.FsCap).TextColor(t.Tx4)
			})
		} else if s.done && s.err == "" && len(s.rows) == 0 {
			ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, "没有结果").TextColor(t.Tx3)
			})
		} else {
			ui.Spacer(c).Grow(1)
		}
	})
}

func (a *App) searchSummary() string {
	s := &a.sr
	switch {
	case s.err != "":
		return "查询有误"
	case s.running:
		if s.res.Total > 0 {
			return "搜索中… 已找到 " + itoa(s.res.Total) + " 处"
		}
		return "搜索中…"
	case s.res.Truncated && s.res.Total == 0:
		return "扫描上限内没有结果，请缩小搜索范围"
	case s.res.Total == 0 && s.scope != "":
		return s.scope + " 内没有结果"
	case s.res.Total == 0:
		return "没有结果"
	}
	extra := ""
	if s.res.Truncated {
		extra = "(已达上限)"
	}
	in := ""
	if s.scope != "" {
		in = "在 " + s.scope + " 内 · "
	}
	return in + itoa(len(s.res.Files)) + " 个文件中 " + itoa(s.res.Total) + " 处结果" + extra
}

// searchBox 是支持前缀图标与尾部控件的输入框(设计稿 .inp)。
func (a *App) searchBox(c *ui.Context, key, icon string, v *string, ph string, trail func(), focus bool) ui.Element {
	t := a.tk
	box := ui.Row(c).Key(key+"-box").Grow(1).MinWidth(0).MinHeight(26).PaddingX(6).Gap(4).AlignItems(ui.Center).Background(t.Raised).Radius(t.RSm()).Border(1, t.Bd2)
	if box.FocusWithin() {
		box.BorderColor(t.Ac)
	}
	var in ui.Element
	box.Children(func() {
		if icon != "" {
			kit.Ic(c, icon, kit.S12).TextColor(t.Tx3)
		}
		in = ui.TextInputBase(c.Key(key), v).Grow(1).MinWidth(0).FontSize(theme.FsBody).Placeholder(ph).PlaceholderColor(t.Tx4).Background(ui.Transparent).BorderWidth(0).Padding(0).FocusRing(false)
		if focus {
			in.AutoFocus()
		}
		if in.Composing() {
			a.sr.composing = true
		} else {
			in.OnShortcut(0, ui.KeyEscape, a.returnFromSearch)
		}
		if trail != nil {
			trail()
		}
	})
	return in
}

// toggleBtn 是小方块开关(设计稿 tgl)。
func (a *App) toggleBtn(c *ui.Context, label string, on *bool, tip string) {
	t := a.tk
	b := ui.ButtonBase(c).Key("tg-"+label).Size(20, 18).Justify(ui.Center).AlignItems(ui.Center).Radius(t.RXs()).FontSize(theme.Px(10.5)).FontWeight(500).Cursor(ui.CursorPointer).Shrink(0).Tooltip(tip)
	switch {
	case *on:
		b.Background(t.AcSoft).TextColor(t.AcTx).Border(1, t.AcLine)
	case b.Hovered():
		b.Background(t.Fill1).TextColor(t.Tx1)
	default:
		b.TextColor(t.Tx3)
	}
	b.OnClick(func() { *on = !*on })
	b.Children(func() { ui.Text(c, label).Font(theme.CodeFont()) })
}

func ignoreRulesToggle(c *ui.Context, includeIgnored *bool) {
	useRules := !*includeIgnored
	tip := "当前遵循忽略规则，点击包含忽略文件"
	if !useRules {
		tip = "当前包含忽略文件，点击恢复忽略规则"
	}
	kit.Ib(c, "filter", kit.IbOpt{Small: true, On: useRules, Toggle: true, Tip: tip}).
		Shrink(0).Role(ui.RoleToggleButton).Checked(useRules).Label("遵循忽略规则").
		OnClick(func() { *includeIgnored = !*includeIgnored })
}

func (a *App) searchRow(c *ui.Context, r srow, i int) {
	t := a.tk
	s := &a.sr
	if f := r.file; f != nil {
		row := a.listNavDrop(ui.ButtonBase(c).Key("sf-"+f.Path), i, len(s.rows), &s.list, 0, searchDropViewH(s)).Height(theme.Px(22)).PaddingX(4).Gap(4).AlignItems(ui.Center).Radius(t.RSm()).Cursor(ui.CursorPointer)
		if row.Hovered() {
			row.Background(t.Fill1)
		}
		row.OnClick(func() {
			s.folded[f.Path] = !s.folded[f.Path]
			s.rows = s.flatten() // 行列表是缓存的拍平结果,折叠状态变了必须重排,否则只有箭头转了、内容不收
		})
		kit.CtxMenu(row, func(m *ui.Menu) { a.searchFileMenu(m, f.Path) })
		row.Children(func() {
			kit.Ic(c, map[bool]string{true: "chevR", false: "chevD"}[s.folded[f.Path]], kit.S12).TextColor(t.Tx3)
			a.fileIc(c, path.Base(f.Path))
			ui.Text(c, path.Base(f.Path)).SingleLine().Shrink(0)
			if d := path.Dir(f.Path); d != "." {
				ui.Text(c, d).FontSize(theme.FsMicro).TextColor(t.Tx4).SingleLine().Shrink(1).MinWidth(0)
			}
			ui.Spacer(c).Grow(1)
			kit.Cnt(c, itoa(r.n), false)
		})
		return
	}
	m := *r.match
	ign := s.isIgnored(m)
	row := a.listNavDrop(ui.ButtonBase(c).Key("sm-"+mkey(m)), i, len(s.rows), &s.list, 0, searchDropViewH(s)).Height(theme.Px(20)).PaddingX(4).PaddingStart(22).Gap(4).AlignItems(ui.Center).Radius(t.RSm()).Cursor(ui.CursorPointer)
	if s.selMatch == mkey(m) {
		kit.SelStyle(row) // 点开过的匹配:选中外观(方案 B 白色浮起卡)
	} else if row.Hovered() {
		row.Background(t.Fill1)
	}
	kit.CtxMenu(row, func(menu *ui.Menu) { a.searchMatchMenu(menu, m) })
	row.OnClick(func() { a.openSearchMatch(m, false) })
	pre, hit, post := search.Preview(m, 60)
	row.Children(func() {
		col := t.Tx2
		if ign {
			col = t.Tx4
		}
		mk := func(text string, col ui.Color, bold, strike bool) ui.Span {
			w := 400
			if bold {
				w = 700
			}
			return ui.Span{Text: text, Color: col, Weight: w, Strikethrough: strike}
		}
		sp := []ui.Span{mk(pre, col, false, false)}
		if s.showRepl && s.repl != "" && !ign {
			if s.previewSig != s.sig || s.previewRepl != s.repl || s.previewCase != s.pc {
				s.preview, _ = search.NewReplacer(s.q(), s.repl)
				s.previewSig, s.previewRepl, s.previewCase = s.sig, s.repl, s.pc
			}
			sp = append(sp, mk(hit, t.Err, false, true), mk(s.preview.PreviewText(m), t.Ok, true, false))
		} else {
			hc := t.AcTx
			if ign {
				hc = t.Tx4
			}
			sp = append(sp, mk(hit, hc, true, ign))
		}
		sp = append(sp, mk(post, col, false, false))
		// 外层容器负责限宽 + 裁剪:RichText 自身的 Shrink 对超长单行不生效,
		// 会把行号挤出面板。
		ui.Box(c).Grow(1).Shrink(1).MinWidth(0).Clip().Children(func() {
			ui.RichText(c, sp...).Font(theme.CodeFont()).FontSize(theme.Px(11.5)).NoWrap()
		})
		if !row.Hovered() {
			ui.Text(c, itoa(m.Line+1)).FontSize(theme.FsMicro).TextColor(t.Tx4).FontFeatures("tnum").Shrink(0)
		} else {
			tip, icon := "忽略此处", "x"
			if ign {
				tip, icon = "恢复此处", "refresh"
			}
			kit.Ib(c, icon, kit.IbOpt{Small: true, Tip: tip, Disabled: s.running || s.replaceTask != nil}).OnClick(func() { s.toggleIgnored(m) })
		}
	})
}

// searchDropViewH 是搜索结果落下动效用的视口高:取上一帧量到的列表高,第一帧还没量到时用一个够大的默认值。
// 此前这里传 0,动效按「没有布局、没有滚动量」判成整屏瞬时出现,切到搜索时结果从来没有自上而下落下。
func searchDropViewH(s *searchState) float32 {
	if s.listH > 0 {
		return s.listH
	}
	return 600
}
