package app

import (
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/demo"
	"gode/internal/kit"
	"gode/internal/theme"
)

// 命令面板(⌘K,设计稿「页面:命令面板」):输入 + 分组列表 + 右侧预览 + 底部提示。
// 无查询时显示常用命令与最近文件;有查询时按模糊得分排序。
// 「主题:切换…」展开二级主题列表,上下移动即时预览,回车确认,Esc 还原。

// palState 是面板的临时状态,每次打开重置。
type palState struct {
	query          string
	sel            int
	sub            string // "" = 主列表;"theme" = 主题二级列表
	origPal        string // 进入主题列表时的主题,Esc 时还原
	lastSel        int    // 上一帧的选中项(变了才滚动到可见)
	filter         string
	lastFilter     string
	listSt         ui.ScrollState
	preview        string
	previewLines   []string
	previewWork    *palettePreviewWork
	diskCheck      *paletteDiskCheck
	fileHint       string
	rankQ          string
	rankEpoch      uint64
	ranked         []scored
	selectedKey    string
	demoScanning   bool
	composing      bool
	mode           string
	terminal       *termPanel
	includeIgnored bool
	symbols        *paletteSymbols
	palAt          time.Time // 列表 stagger 起点
}

// palItem 是列表里的一项。
type palItem struct {
	group  string // 命令 / 文件 / 主题
	icon   string
	title  string
	right  string // 右侧文字(快捷键 / 项目名 / 目录)
	desc   string // 预览里的说明
	path   string // 文件项的相对路径
	theme  string // 主题项的主题 id
	run    func() // 执行(返回后面板关闭,除非 keep)
	keep   bool   // 执行后不关闭(进入二级列表)
	off    bool   // 置灰:不能执行
	offWhy string
}

// 主题的副标题(设计稿 U.THEMES)。
var themeSub = map[string]string{
	"paper": "暖白 · 橙", "mist": "冷灰 · 靛蓝", "celadon": "灰绿 · 松石",
	"ink": "暖黑 · 橙", "graphite": "中性黑 · 钴蓝", "aurora": "深蓝 · 堇紫",
	"glow": "液态玻璃 · 象牙白 · 陶土橙", "glow-night": "液态玻璃 · 暖石板 · 陶土橙",
}

const (
	palRowH  = 28
	palCapH  = 24
	palListH = 250
)

// openPalette 打开面板并重置状态。
func (a *App) openPalette() {
	a.openPaletteMode("")
}

func (a *App) openPaletteMode(mode string) {
	a.pq.stopSymbolSearch()
	a.pq = palState{lastSel: -1, mode: mode, terminal: a.termFocusWithin}
	a.paletteOn = true
	a.pq.palAt = kit.Now()
	log.Debug("打开命令面板")
}

// closePalette 关闭面板;还在主题预览中就还原。
func (a *App) closePalette() {
	a.pq.stopSymbolSearch()
	if a.pq.sub == "theme" && a.pq.origPal != "" && a.pal.ID != a.pq.origPal {
		a.previewPalette(a.pq.origPal) // 取消:还原(偏好没动过,不必写)
	}
	a.paletteOn = false
	a.pq.sub = ""
}

// previewPalette 临时套用主题(命令面板里上下移动时预览),不写偏好。
func (a *App) previewPalette(id string) {
	a.pal = theme.Find(id)
	a.accent = a.accentPref()
	a.retheme()
}

// setPalette / setScheme 换主题与布局方案并记进偏好(命令面板确认、设置页共用)。
func (a *App) setPalette(id string) { a.prefs.Set(kTheme, id); a.applyPrefs() }
func (a *App) setScheme(id string)  { a.prefs.Set(kScheme, id); a.applyPrefs() }

// descHit 用说明文字做子串匹配(不区分大小写)。至少 2 个字符才匹配,免得单字查询把说明里的字都撞上。
func descHit(q, desc string) bool {
	if len([]rune(q)) < 2 || desc == "" {
		return false
	}
	return strings.Contains(strings.ToLower(desc), strings.ToLower(q))
}

// fuzzy 是子序列模糊匹配:返回得分(越大越好),不匹配为 -1。
// 连续命中、词首命中与靠前命中加分,与 VS Code 的快速打开手感接近。
func fuzzy(q, s string) int {
	return fuzzyScore([]rune(strings.ToLower(q)), s)
}

func fuzzyScore(query []rune, text string) int {
	if len(query) == 0 {
		return 0
	}
	score, matched, index, lastMatch := 0, 0, 0, -2
	var previous rune
	for _, char := range text {
		if unicode.ToLower(char) == query[matched] {
			score += 10 - index/8
			if lastMatch == index-1 {
				score += 8
			}
			if index == 0 || !unicode.IsLetter(previous) && !unicode.IsDigit(previous) {
				score += 6
			}
			matched++
			if matched == len(query) {
				return max(score, 0)
			}
			lastMatch = index
		}
		previous = char
		index++
	}
	return -1
}

// palCommands 是全部命令;common 标记「欢迎列表」里出现的常用项。
func (a *App) palCommands() (cmds []palItem, common map[int]bool) {
	add := func(icon, title, right, desc string, run func()) int {
		cmds = append(cmds, palItem{group: "命令", icon: icon, title: title, right: right, desc: desc, run: run})
		return len(cmds) - 1
	}
	common = map[int]bool{}
	addPal := func(icon, title, right, desc string, ok bool, why string, run func()) {
		i := add(icon, title, right, desc, run)
		if !ok {
			cmds[i].off, cmds[i].offWhy = true, why
		} else {
			common[i] = true
		}
	}
	common[add("palette", "主题:切换…", "⏎ 展开", "展开主题列表。上下移动时即时预览,回车确认,Esc 还原。", func() {
		a.pq.sub, a.pq.origPal, a.pq.query, a.pq.sel = "theme", a.pal.ID, "", 0
		for i, p := range theme.Palettes {
			if p.ID == a.pal.ID {
				a.pq.sel = i
			}
		}
	})] = true
	cmds[0].keep = true
	zen := "进入专注模式"
	if a.zenLayout != nil {
		zen = "退出专注模式"
	}
	add("max", zen, "", "临时收起两侧和底部面板。退出专注模式会恢复原布局。", a.toggleZen)
	add("code", "Go：切换当前行断点", a.shortcutDisplay("goBreakpoint"), "在当前 Go 源文件添加或移除行断点。", a.toggleGoBreakpoint)
	if a.goTask == nil || a.goTask.debug != nil {
		add("code", "Go：调试或继续", a.shortcutDisplay("goDebug"), "通过本机 Delve 调试当前 Go 包，使用已保存的文件。", a.startOrContinueGo)
	}
	if a.goTask == nil {
		add("code", "Go：构建项目", "", "在当前模块执行 go build ./...，使用已保存的文件。", func() { a.startGoTask("build") })
		add("code", "Go：测试项目", "", "在当前模块执行 go test ./...，使用已保存的文件。", func() { a.startGoTask("test") })
	} else {
		add("x", "Go：停止任务", "", "终止本次构建或测试。", a.stopGoTask)
	}
	if a.ide.canUndoRename() {
		add("edit", "撤销跨文件重命名", "", "一起撤销上一次符号重命名涉及的所有文件。", a.undoRename)
	}
	if tb := a.ide.cur(); tb != nil && tb.buf != nil && isMarkdownFile(tb.path) {
		add("cols", "Markdown：并排预览", "", "在另一分栏实时预览当前文件，继续编辑源码。", func() { a.splitMarkdown(tb) })
		add("code", "Markdown:切换预览 / 源码", "", "当前 Markdown 标签在渲染后直接编辑与源码之间切换,两边读写同一份文本。", a.toggleMdView)
	}
	if a.ide.cur().canZoomCode() {
		add("search", "编辑器:放大字号", "⌘+", "编辑器字号 +1(最大 24 px)。", func() { a.setEditorFont(a.prefs.Int(pEdFont, edFontDefault) + 1) })
		add("search", "编辑器:缩小字号", "⌘-", "编辑器字号 −1(最小 9 px)。", func() { a.setEditorFont(a.prefs.Int(pEdFont, edFontDefault) - 1) })
		add("refresh", "编辑器:重置字号", "⌘0", "把编辑器字号恢复为默认的 13 px。", a.resetEditorFont)
	}
	if tb := a.ide.cur(); tb != nil && tb.buf != nil && tb.virt == "" && !tb.diff {
		add("align", "格式化文档", a.shortcutDisplay("format"), "有语言服务器就交给它,否则用内置格式化(Go / JSON / Markdown / 文本)。", a.formatDoc)
		add("wrap", "切换自动换行", a.shortcutDisplay("wrap"), "编辑器与差异视图共用的偏好 editor.wrap。", a.toggleWrap)
		add("code", "切换高亮当前所在范围", "", "行号槽竖条标出光标所在的函数 / 方法块;再按一次关闭。", a.toggleScopeHighlight)
		add("list", "转到行…", a.shortcutDisplay("gotoLine"), "在当前文件跳到指定行,支持 行:列。", a.openGotoLine)
		if a.foldWhy(tb) == "" {
			add("chevD", "折叠当前块", a.shortcutDisplay("fold"), "折叠光标所在的代码块(函数、类型、括号块、缩进块)。", func() { a.foldRun(tb, editor.Fold, "折叠") })
			add("chevR", "展开当前块", a.shortcutDisplay("unfold"), "展开光标所在位置折叠起来的块。", func() { a.foldRun(tb, editor.Unfold, "展开") })
			add("chevD", "全部折叠", "⌘K ⌘0", "把文件里所有可折叠的块折起来。", func() { a.foldRun(tb, editor.FoldAll, "全部折叠") })
			add("chevR", "全部展开", "⌘K ⌘J", "展开文件里所有折叠的块。", func() { a.foldRun(tb, editor.UnfoldAll, "全部展开") })
		}
		add("layers", "块注释", a.shortcutDisplay("blockComment"), "用块注释包裹选区;无块注释时改用行注释。", a.toggleBlockComment)
		okMc, whyMc := a.tbCodeEditable(tb)
		addPal("code", "触发代码补全", "Ctrl+Space", "在光标处请求候选；接受时一并应用语言服务器返回的导入编辑。", okMc, whyMc, func() {
			a.focusEditor = tb
			tb.st.Run(editor.ShowCompletions)
		})
		addPal("edit", "添加下一个匹配", a.shortcutDisplay("selectNext"), "在当前词上重复添加选区。", okMc, whyMc, func() { a.mcRun(tb, editor.SelectNext) })
		addPal("code", "选中所有匹配", a.shortcutDisplay("selectAllMatches"), "把当前词的所有出现变成多个光标。", okMc, whyMc, func() { a.mcRun(tb, editor.SelectAllMatches) })
		addPal("edit", "回到单光标", "Esc", "只保留主插入点。", okMc, whyMc, func() { a.mcSingle(tb) })
	}
	common[add("search", "在项目中搜索", a.shortcutDisplay("search"), "在整个项目里搜索 / 替换文本,支持正则、全词、包含与排除。", func() { a.OpenSearch() })] = true
	add("swap", "项目内替换", a.shortcutDisplay("projectReplace"), "打开搜索和替换栏，不会直接修改文件。", a.openProjectReplace)
	if a.wsShown() && !a.bottomPanelMaximized() {
		if len(a.ide.paneTabs(a.ide.paneSel)) > 1 {
			add("arrow", "下一个标签", a.shortcutDisplay("nextTab"), "按选定的顺序切换当前分栏中的标签。", func() { a.stepEditorTab(1) })
			add("arrowL", "上一个标签", a.shortcutDisplay("prevTab"), "按选定的顺序切换当前分栏中的标签。", func() { a.stepEditorTab(-1) })
		}
		add("rows", "向下拆分", a.shortcutDisplay("splitDown"), "使用上下两个编辑器分栏。", func() { a.splitEditor(2) })
	}
	common[add("branch", "源代码管理", a.shortcutDisplay("scm"), "查看改动、暂存与提交,浏览提交图谱。", func() { a.OpenSCM() })] = true
	common[add("branch", "Git:切换分支…", "", "搜索本地与远程分支并切换;输入新名字可创建并切换。", func() { a.OpenQuick("branch", "") })] = true
	common[add("folder", "添加项目…", "", "打开一个项目文件夹。", a.openAddProject)] = true
	common[add("sliders", "设置:外观", a.shortcutDisplay("settings"), "选择主题、布局和强调色，调整壁纸与窗口。", func() { a.openSettings("appearance") })] = true
	common[add("gear", "设置:通用", "", "打开设置的「通用」。", func() { a.openSettings("general") })] = true
	for _, tab := range settingsTabs {
		if tab.id == "appearance" || tab.id == "general" {
			continue
		}
		tab := tab
		desc := "打开设置的「" + tab.title + "」。"
		if tab.desc != "" {
			desc = tab.desc
		}
		common[add(tab.icon, "设置:"+tab.title, "", desc, func() { a.openSettings(tab.id) })] = true
	}
	common[add("panelL", "显示 / 隐藏导航栏", a.shortcutDisplay("nav"), "收起或展开左侧导航栏。", func() { a.sideOpen = !a.sideOpen })] = true
	if !a.secondary {
		add("win", "新建窗口", a.shortcutDisplay("newWin"), "用独立窗口打开编辑器。", func() { a.SpawnNewWindow(a.proj) })
	}
	add("terminal", "显示 / 隐藏底部面板", a.shortcutDisplay("panel"), "终端、问题、输出所在的底部面板。", func() { a.ide.bottomOpen = !a.ide.bottomOpen })
	add("panelB", "最大化 / 还原底部面板", a.shortcutDisplay("panelMax"), "扩大底部面板，或回到原来的高度。", a.togglePanelMax)
	add("alert", "显示 / 隐藏问题面板", a.shortcutDisplay("problems"), "切换底部的诊断列表。", func() { a.toggleShortcutPanel("problems") })
	add("terminal", "显示 / 隐藏底部终端", a.shortcutDisplay("toggleTerminal"), "切换底部终端，不关闭已有会话。", func() { a.toggleShortcutPanel("term") })
	add("terminal", "新建底部终端", a.shortcutDisplay("newTerminal"), "在底部新建终端；没有项目时提示打开文件夹。", a.newShortcutTerminal)
	addPal("panelR", "切换右侧面板", a.shortcutDisplay("rightPanel"), "显示或隐藏右侧面板，保留已打开的视图。", !a.bottomPanelMaximized(), rightPanelBlocked, a.toggleRightPanel)
	addPal("folder", "在右侧显示文件树", "", "在编辑区右侧浏览项目，右键可新建文件或文件夹。", !a.bottomPanelMaximized(), rightPanelBlocked, a.openRightFiles)
	addPal("terminal", "在右侧打开终端", "", "从当前项目启动右侧终端，或切回已有会话。", !a.bottomPanelMaximized(), rightPanelBlocked, a.openRightTerminal)
	for _, act := range termCommandActions {
		tp := a.pq.terminal
		available := false
		if a.visibleTerminal(tp) {
			_, available = tp.nearbyCommand(act.step, act.failed)
		}
		addPal("terminal", "终端："+act.title, termCommandKey(act.key), "定位当前终端中由 Shell 集成标记的命令。", available, "当前终端没有可跳转的命令", func() {
			a.moveToTerminalCommand(tp, act.step, act.failed)
		})
	}
	add("download", "保存当前文件", a.shortcutDisplay("save"), "把当前编辑器标签写回磁盘。", a.saveCurrent)
	for _, s := range theme.Schemes {
		s := s
		add("cols", "布局:"+s.Name, "", "把整个窗口切到「"+s.Name+"」布局方案。", func() { a.setScheme(s.ID) })
	}
	if a.demoExtra {
		add("fork", "演示:打开合并冲突", "", "写入一个带冲突标记的文件并打开三方合并标签。", a.demoConflict)
		for _, ph := range demo.UpdatePhases() {
			ph := ph
			add("download", "演示:更新 · "+ph.Label, "", "切换状态栏、关于与 upd 弹层的更新阶段。", func() {
				a.SeedUpdateDemo(ph.ID, ph.Pct)
			})
		}
	}
	add("fork", "Git:打开提交图谱", "", "在工作区打开完整的 Git 图谱(搜索、详情、右键操作)。", a.openGraph)
	add("spark", "演示:动效总览…", "", "集中查看并重放常见动效;可切换「减少动效」对比。", a.openMotionCatalog)
	return cmds, common
}

// palItems 按当前查询产出要显示的项(已按组排好)。
func (a *App) palItems() []palItem {
	q := strings.TrimSpace(a.pq.query)
	a.pq.filter = q
	a.pq.fileHint = ""
	if a.pq.sub == "theme" {
		var out []palItem
		for _, p := range theme.Palettes {
			if q != "" && fuzzy(q, p.Name+" "+p.ID) < 0 {
				continue
			}
			out = append(out, palItem{group: "主题", icon: "palette", title: p.Name, right: themeSub[p.ID], theme: p.ID, desc: themeSub[p.ID],
				run: func() {}})
		}
		return out
	}
	commands := a.pq.mode == "commands" || strings.HasPrefix(q, ">")
	if commands {
		q = strings.TrimSpace(strings.TrimPrefix(q, ">"))
		if strings.EqualFold(q, "format") {
			q = "格式化文档"
		}
	} else if items, ok := a.paletteSymbolItems(q); ok {
		return items
	}
	a.pq.stopSymbolSearch()
	fileQuery := q
	if !commands {
		if prefix, line, col, ok := parsePathLine(q); ok {
			if prefix == "" {
				return []palItem{{group: "命令", icon: "list", title: "转到第 " + itoa(line+1) + " 行",
					right: "当前文件", desc: "在当前编辑器标签跳到该行并选中。", run: func() { a.gotoLineInCurrent(line, col) }}}
			}
			fileQuery = prefix
			a.pq.filter = fileQuery
		}
	}
	var cmds []palItem
	var common map[int]bool
	if (commands || a.pq.mode != "files") && fileQuery == q {
		cmds, common = a.palCommands()
	}
	var cs, fs []scored
	var recent []palItem // 无查询时置顶的「最近使用」(最近执行的命令,新→旧)
	var recentUsed map[int]bool
	if q == "" && (commands || a.pq.mode != "files") {
		recent, recentUsed = a.palRecentItems(cmds)
	}
	for i, cm := range cmds {
		if q == "" {
			if common[i] && !recentUsed[i] {
				cs = append(cs, scored{cm, 0, i})
			}
			continue
		}
		if sc := fuzzy(q, cm.title); sc >= 0 {
			cs = append(cs, scored{cm, sc, i})
		} else if descHit(q, cm.desc) {
			// 标题没命中时看说明文字(如搜「主题」找到「设置:外观」),排在标题命中之后
			cs = append(cs, scored{cm, -1000, i})
		}
	}
	if commands {
		// 命令模式直接使用已匹配的命令。
	} else if q == "" {
		seen := map[string]bool{}
		paths := make([]string, 0, 20)
		for _, p := range a.ide.recentFiles {
			seen[p] = true
			paths = append(paths, p)
		}
		for _, tb := range a.allFileTabs() {
			if !isFileTab(tb) || tb.diff || seen[tb.path] {
				continue
			}
			seen[tb.path] = true
			paths = append(paths, tb.path)
		}
		for i, p := range paths {
			if i >= 20 {
				break
			}
			item := a.fileItem(p)
			if i < len(a.ide.recentFiles) {
				item.group = "最近访问"
			}
			fs = append(fs, scored{item, 0, i})
		}
	} else if candidate, explicit := a.paletteAbsFile(fileQuery); explicit {
		if candidate != nil {
			fs = append(fs, *candidate)
		}
	} else {
		fs = a.rankedPaletteFiles(filepath.ToSlash(fileQuery))
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].score > cs[j].score })
	order := [][]scored{cs, fs}
	if q != "" {
		order = [][]scored{fs, cs}
	}
	out := recent
	for _, g := range order {
		for _, s := range g {
			out = append(out, s.palItem)
		}
	}
	return out
}

type scored struct {
	palItem
	score, ord int
}

func (a *App) fileItem(p string) palItem {
	dir := ""
	if i := strings.LastIndex(p, "/"); i >= 0 {
		dir = p[:i]
	}
	name := p[strings.LastIndex(p, "/")+1:]
	return palItem{group: "文件", icon: fileIcon(name), title: name, right: dir, path: p, desc: p,
		run: func() {
			a.paletteOpenFile(p, a.pq.query)
		}}
}

// palRowY 返回第 i 项的顶边(含前面的分组标题),与渲染保持同一套尺寸。
func palRowY(items []palItem, i int) (top, h float32) {
	var y float32 = 4
	last := ""
	for k, it := range items {
		if it.group != last {
			y += palCapH
			last = it.group
		}
		if k == i {
			return y, palRowH
		}
		y += palRowH
	}
	return y, palRowH
}

// paletteView 渲染面板(浮层)。
func (a *App) paletteView(c *ui.Context) {
	if a.paletteOn && !a.pq.composing && c.Shortcut(0, ui.KeyEscape) {
		a.closePalette()
		return
	}
	if a.dlgClosing == "palette" && kit.Since(a.dlgCloseAt) >= kit.DurFast {
		a.dlgClosing, a.dlgSeen = "", ""
		a.pq = palState{}
		return
	}
	if !a.paletteOn && a.dlgClosing != "palette" {
		return
	}
	t := a.tk
	if a.paletteOn && a.pq.palAt.IsZero() {
		a.pq.palAt = kit.Now()
	}
	// 上下 / 回车只在面板开着时处理;输入框不吃 Up / Down
	items := a.palItems()
	if a.pq.filter != a.pq.lastFilter {
		a.pq.sel = 0
	} else if a.pq.selectedKey != "" {
		for i, item := range items {
			if paletteItemKey(item) == a.pq.selectedKey {
				a.pq.sel = i
				break
			}
		}
	}
	if a.pq.sel >= len(items) {
		a.pq.sel = len(items) - 1
	}
	if a.pq.sel < 0 {
		a.pq.sel = 0
	}
	if len(items) > 0 {
		a.pq.selectedKey = paletteItemKey(items[a.pq.sel])
	}
	move := func(d int) {
		if len(items) == 0 {
			return
		}
		a.pq.sel = (a.pq.sel + d + len(items)) % len(items)
		a.pq.selectedKey = paletteItemKey(items[a.pq.sel])
	}
	run := func(i int) {
		if i < 0 || i >= len(items) {
			return
		}
		it := items[i]
		if a.pq.sub == "theme" {
			a.setPalette(it.theme)
			a.pq.origPal = a.pal.ID
			log.Info("切换主题", "palette", it.theme)
			a.closePalette()
			return
		}
		a.palRecordRecent(it)
		it.run()
		if !it.keep {
			a.closePalette()
		}
	}
	// 主题列表里上下移动即时预览
	if a.pq.sub == "theme" && len(items) > 0 && items[a.pq.sel].theme != a.pal.ID {
		a.previewPalette(items[a.pq.sel].theme)
		t = a.tk
	}
	a.dialogOpen("palette", a.paletteOn, func(open *bool) {
		ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
			backdrop.Background(t.Scrim).Justify(ui.Start).AlignItems(ui.Center).Padding(96, 0, 0, 0)
			pw := float32(620)
			if a.winW > 0 && a.winW < palHidePrv {
				pw = min(520, a.winW-24)
				if pw < 280 {
					pw = max(280, a.winW-24)
				}
			}
			panel.Width(pw).Background(t.Raised).Radius(t.RXl()).Clip().Column()
			for _, s := range t.Shadow3() {
				panel.Shadow(s.X, s.Y, s.Blur, s.Spread, s.Color)
			}
			kit.Float(panel)
			panel.Border(1, t.Bd1)
			a.dialogIn("palette", backdrop, panel)
			panel.Children(func() {
				// 输入行
				ui.Row(c).Height(44).PaddingX(14).Gap(10).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(t.Bd1).Children(func() {
					kit.Ic(c, "search", kit.S16).TextColor(t.Tx3)
					placeholder := "搜索命令与文件"
					switch {
					case a.pq.sub == "theme":
						placeholder = "筛选主题…"
					case a.pq.mode == "files":
						placeholder = "快速打开文件"
					case a.pq.mode == "commands":
						placeholder = "执行命令"
					}
					in := ui.TextInputBase(c.Key("pal-in"), &a.pq.query).Grow(1).MinWidth(0).FontSize(theme.FsTitle).AutoFocus().
						Placeholder(placeholder).PlaceholderColor(t.Tx4)
					if a.pq.mode == "files" {
						ignoreRulesToggle(c.Key("pal-ignore-rules"), &a.pq.includeIgnored)
					}
					a.pq.composing = in.Composing()
					if a.pq.composing {
						return
					}
					in.OnSubmit(func() {
						run(a.pq.sel)
					})
					in.OnShortcut(0, ui.KeyEscape, func() { a.closePalette() })
					// 单行输入框会自己吃 ↑↓(跳到行首 / 行尾),所以挂在输入框自己的快捷键上
					in.OnShortcut(0, ui.KeyDown, func() { move(1) })
					in.OnShortcut(0, ui.KeyUp, func() { move(-1) })
					in.OnShortcut(ui.Ctrl, ui.KeyN, func() { move(1) })
					in.OnShortcut(ui.Ctrl, ui.KeyP, func() { move(-1) })
				})
				ui.Row(c).Height(palListH).AlignItems(ui.Stretch).Children(func() {
					a.palList(c, items, run)
					if a.winW >= palHidePrv || a.winW <= 0 {
						a.palPreview(c, items)
					}
				})
				ui.Row(c).Height(theme.Px(28)).PaddingX(12).Gap(12).AlignItems(ui.Center).FontSize(theme.FsCap).TextColor(t.Tx3).
					BorderWidth(1, 0, 0, 0).BorderColor(t.Bd1).Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() { kit.Kbd(c, "↑", "↓"); ui.Text(c, "选择") })
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() { kit.Kbd(c, "⏎"); ui.Text(c, "执行") })
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() { kit.Kbd(c, "esc"); ui.Text(c, "关闭") })
					ui.Spacer(c).Grow(1)
					hint := "共 " + itoa(len(items)) + " 项"
					if a.pq.fileHint != "" {
						hint = a.pq.fileHint
					}
					ui.Text(c, hint)
				})
			})
		})
		// 点面板外的遮罩(或 Esc)会把 *open 置 false;要同步回 paletteOn,否则面板只闪一下又留着
		// (与项目对话框同一做法)。主题预览中关闭会还原主题。
		if !*open && a.paletteOn {
			a.closePalette()
		}
	})
}

// palList 是左侧分组列表(可滚动,键盘移动时保证选中项可见)。
func (a *App) palList(c *ui.Context, items []palItem, run func(int)) {
	t := a.tk
	st := &a.pq.listSt
	if a.pq.sel != a.pq.lastSel || a.pq.filter != a.pq.lastFilter {
		top, h := palRowY(items, a.pq.sel)
		switch {
		case top < st.Y+palCapH && a.pq.sel == 0:
			st.Y = 0
		case top < st.Y:
			st.Y = top - palCapH
		case top+h > st.Y+palListH:
			st.Y = top + h - palListH + 4
		}
		if st.Y < 0 {
			st.Y = 0
		}
		a.pq.lastSel, a.pq.lastFilter = a.pq.sel, a.pq.filter
	}
	kit.VScroll(c).Key("pal-list").TrackScroll(st).Grow(1).MinWidth(0).Children(func() {
		ui.Column(c).Padding(4).Children(func() {
			last := ""
			for i, it := range items {
				if it.group != last {
					last = it.group
					ui.Row(c).Height(palCapH).PaddingX(8).AlignItems(ui.Center).FontSize(theme.FsMicro).FontWeight(500).TextColor(t.Tx3).
						Children(func() { ui.Text(c, it.group) })
				}
				i, it := i, it
				row := ui.ButtonBase(c).Key("pal-" + itoa(i)).Height(palRowH).PaddingX(8).Gap(8).Radius(t.RSm()).AlignItems(ui.Center).Cursor(ui.CursorDefault)
				kit.StaggerRise(row, i, a.pq.palAt, a.frameSoon)
				switch {
				case it.off:
					row.TextColor(t.Tx4)
				case i == a.pq.sel:
					row.Background(t.AcSoft).TextColor(t.AcTx)
				case row.Hovered():
					row.Background(t.Fill1)
				}
				row.OnClick(func() {
					if it.off {
						if it.offWhy != "" {
							a.toast = it.offWhy
						}
						return
					}
					run(i)
				})
				row.Children(func() {
					if it.theme != "" {
						p := theme.Find(it.theme)
						ui.Box(c).Size(8, 8).Radius(4).Background(ui.Hex(p.Accent)).Shrink(0)
					} else if it.path != "" {
						a.fileIc(c, it.title)
					} else {
						kit.Ic(c, it.icon, kit.S12)
					}
					ui.Text(c, it.title).Grow(1).SingleLine()
					if it.theme != "" && it.theme == a.pq.origPal {
						ui.Text(c, "当前").FontSize(theme.FsCap).TextColor(t.Tx3)
					}
					if it.right != "" {
						col := t.Tx3
						if i == a.pq.sel {
							col = t.AcTx
						}
						ui.Text(c, it.right).FontSize(theme.FsCap).TextColor(col).SingleLine().Shrink(1).MinWidth(0)
					}
				})
			}
			if len(items) == 0 && a.pq.fileHint != paletteScanningHint && (a.pq.symbols == nil || a.pq.symbols.done) {
				ui.Row(c).Height(60).Justify(ui.Center).AlignItems(ui.Center).TextColor(t.Tx3).Children(func() { ui.Text(c, "没有匹配的项") })
			}
		})
	})
}

// palPreview 是右侧预览栏(sunken 底):主题列表 / 文件开头 / 命令说明。
func (a *App) palPreview(c *ui.Context, items []palItem) {
	t := a.tk
	var cur *palItem
	if a.pq.sel >= 0 && a.pq.sel < len(items) {
		cur = &items[a.pq.sel]
	}
	ui.Column(c).Width(230).Shrink(0).Padding(10, 12).Background(t.Sunken).BorderWidth(0, 0, 0, 1).BorderColor(t.Bd1).Clip().Children(func() {
		if cur == nil {
			return
		}
		showThemes := a.pq.sub == "theme" || cur.title == "主题:切换…"
		switch {
		case cur.path != "":
			ui.Row(c).Gap(6).AlignItems(ui.Center).Margin(0, 0, 4, 0).Children(func() {
				a.fileIc(c, cur.title)
				ui.Text(c, cur.title).FontWeight(500).SingleLine()
			})
			ui.Text(c, cur.path).FontSize(theme.FsCap).TextColor(t.Tx3).SingleLine().Margin(2, 0, 8, 0)
			for _, ln := range a.filePreview(cur.path, 16) {
				kit.Mono(c, ln, t.Tx2).FontSize(theme.Px(10.5)).SingleLine()
			}
		default:
			title := cur.title
			if a.pq.sub == "theme" {
				title = "主题:切换…"
			}
			ui.Text(c, title).FontWeight(500)
			desc := cur.desc
			if a.pq.sub == "theme" {
				desc = "展开主题列表。上下移动时即时预览,回车确认,Esc 还原。"
			}
			ui.Text(c, desc).FontSize(theme.FsCap).TextColor(t.Tx3).LineHeight(1.5).Margin(4, 0, 10, 0)
			if showThemes {
				for _, p := range theme.Palettes {
					ui.Row(c).Height(theme.Px(20)).Gap(8).AlignItems(ui.Center).FontSize(theme.FsCap).Children(func() {
						ui.Box(c).Size(8, 8).Radius(4).Background(ui.Hex(p.Accent)).Shrink(0)
						ui.Text(c, p.Name)
						ui.Text(c, themeSub[p.ID]).TextColor(t.Tx4)
					})
				}
			}
		}
	})
}

// OpenPalette 打开命令面板并预填查询(截图 / 调试用)。
func (a *App) OpenPalette(q string) {
	a.openPalette()
	a.pq.query = q
}
