package app

import (
	"cmp"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/egoist/mygo/ui"

	"gode/internal/demo"
	"gode/internal/kit"
	"gode/internal/term"
	"gode/internal/theme"
)

// 真实终端面板:界面只做三件事——量出能放下多少列 / 行并通知内核改大小、把内核的画面快照画成
// 带色文字、把按键翻译成仿真器的按键事件。shell 的启动、输出解析都在 internal/term。

// termDebugDone:GODE_TERM_CMD 只对进程里第一个启动的终端生效。
var termDebugDone bool

// 终端字号与行高(设置「终端 → 字号」改它;行高 = 字号 × 1.6)。
var (
	termFont   float32 = 13
	termLineH  float32 = 13 * 1.6
	termFamily         = "monospace" // 终端字体(设置 → 终端 → 字体;空 = 系统等宽)
)

// termPanel 是一个终端会话的状态。
type termPanel struct {
	t          *term.Term
	label      string // 用户重命名的标签名(空 = 走标题优先级)
	demoTitle  string // 演示 / 截图用 OSC 标题替身(非演示应为空)
	err        string // 启动失败或取消后的说明
	starting   bool
	resizing   bool
	detached   atomic.Bool
	launch     atomic.Pointer[term.Term]
	rightID    int
	preview    string
	reflowDemo *term.Term
	cmdNav     termCommandNav
	cellW      float32
	wantC      int // 面板量出的目标列 / 行(还没改到 pty 上,等尺寸稳定,见 realTerminal)
	wantR      int
	wantAt     time.Time // 目标列 / 行最近一次变化的时刻
	st         ui.ScrollState
	waits      int    // 等待量出大小的帧数(防止面板根本没有尺寸时空转)
	pend       ui.Key // 按下了会打出字的键,还在等 InputText
	pendSeq    int    // pend 的代号(超时补发时认它,免得补发后来的键)
	pendSh     bool
	compose    bool   // 输入法正在组字
	preedit    string // 组字中的文字(显示在光标处,提交时由 InputText 送入)
	focusIt    bool   // 下一帧把键盘焦点给终端(刚启动 / 刚重启)
	selFresh   bool   // 这一次按下产生了新选区,松手时若开了「选择即复制」就复制
	initCmd    string // shell 起来后自动输入的一条命令(安装语言服务器用)
	cwd        string // 起始目录(空 = 项目根;文件树「在此处打开终端」用)

	scr       *term.Screen // 最近一帧的画面快照(选择 / 搜索 / 链接按它换算)
	viewH     float32      // 可视高度(搜索命中滚到中间用)
	viewTop   float32
	sel       termSel
	drag      termDrag
	find      termFind
	mouseDown uv.Mouse
	hover     cellPos // 鼠标悬停的格
	hoverOn   bool
	hoverMods ui.Modifiers
	link      *termLink // 当前悬停的链接(⌘ 按住时才有)
	nerdWarn  string    // Nerd Font 缺字形提示(见 term_nerd.go)
	over      []ui.Rect // 画在正文上的控件(提示条、搜索条、回到底部)的区域,相对正文左上角;正文的选择 / 鼠标处理要放过它们
	bodyR     ui.Rect   // 正文上一帧的窗口坐标区域
	nerdKey   string    // 上次判断时的「画面版本|字体|扫描完成」,没变就不重判
	bellUntil time.Time // 视觉响铃闪屏截止
}

// redraw 让窗口重画一帧(终端输出到达时由内核的通知调用,任意 goroutine)。
func (a *App) redraw() {
	if a.win != nil {
		a.win.Update(func() {})
	}
}

// closeTerm 结束当前工作区的终端进程(切项目、重启、退出时)。
func (a *App) closeTerm() {
	for _, tp := range a.ide.tps {
		a.detachTerm(tp)
	}
	a.closeRightTerminals()
	a.ide.tps, a.ide.tpSel = nil, 0
	a.termFocus, a.termFocusWithin, a.termPasteReq = nil, nil, nil
}

// newTerm 新建一个终端标签并切过去(新 shell 在面板下一次渲染量出大小后启动)。
func (a *App) newTerm() {
	var cw float32
	if len(a.ide.tps) > 0 {
		cw = a.ide.tpc().cellW
	}
	a.ide.tps = append(a.ide.tps, &termPanel{cellW: cw, focusIt: true})
	a.ide.tpSel = len(a.ide.tps) - 1
	a.ide.bottomOpen, a.ide.bottomTab = true, "term"
	a.panelFlashAt = kit.Now()
	log.Info("新建终端标签", "index", a.ide.tpSel)
	a.redraw()
}

// closeTermTab 关掉第 i 个终端标签(结束它的 shell);最后一个关掉后留一个空白标签,下次显示时重开。
func (a *App) closeTermTab(i int) {
	if i < 0 || i >= len(a.ide.tps) {
		return
	}
	a.detachTerm(a.ide.tps[i])
	cw := a.ide.tpc().cellW
	a.ide.tps = slices.Concat(a.ide.tps[:i], a.ide.tps[i+1:])
	if len(a.ide.tps) == 0 {
		a.ide.tps = []*termPanel{{cellW: cw}}
	}
	if a.ide.tpSel >= len(a.ide.tps) {
		a.ide.tpSel = len(a.ide.tps) - 1
	}
	if a.ide.tpSel < 0 {
		a.ide.tpSel = 0
	}
	a.ide.tpc().focusIt = true
	log.Info("关闭终端标签", "remaining", len(a.ide.tps))
	a.redraw()
}

// CloseTerminals 应用退出前调用:结束所有终端子进程。
func (a *App) CloseTerminals() { a.stopGoTask(); a.closeTerm(); a.lspReset() }

// shellName 是标签上显示的 shell 名。
func shellName() string {
	name := filepath.Base(term.DefaultShell())
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(name), ".exe") {
		name = name[:len(name)-len(".exe")]
	}
	return name
}

func (a *App) stopTerminal(tm *term.Term) {
	if tm == nil {
		return
	}
	if runtime.GOOS == "windows" {
		a.bg("关闭 ConPTY", func() func() { tm.Close(); return nil })
	} else {
		tm.Close()
	}
}

func (a *App) detachTerm(tp *termPanel) {
	a.blurTerminal(tp)
	if a.pq.terminal == tp {
		a.pq.terminal = nil
	}
	if a.winMenus.terminal == tp {
		a.winMenus.terminal = nil
	}
	tp.detached.Store(true)
	a.stopTerminal(cmp.Or(tp.t, tp.launch.Swap(nil)))
}

func (a *App) startTerminal(tp *termPanel, cols, rows int) {
	tp.starting = true
	opts := a.TermStartOpts(cols, rows, cmp.Or(tp.cwd, a.proj))
	opts.OnBell = func() {
		a.onUI(func() {
			if !tp.detached.Load() {
				a.termBell(tp)
			}
		})
	}
	command := tp.initCmd
	if command == "" && !termDebugDone {
		command, termDebugDone = os.Getenv("GODE_TERM_CMD"), true
	}
	a.bg("启动终端", func() func() {
		tm, err := term.Start(opts)
		if err == nil {
			tp.launch.Store(tm)
			if tp.detached.Load() {
				tp.launch.Store(nil)
				tm.Close()
				return nil
			}
		}
		if err == nil && runtime.GOOS != "windows" && opts.Integration && !tm.Integrated() {
			tm.SendText(term.IntegrationCmd(cmp.Or(opts.Shell, term.DefaultShell())))
		}
		if err == nil && command != "" {
			newline := "\n"
			if runtime.GOOS == "windows" {
				newline = "\r"
			}
			tm.SendText(command + newline)
			log.Info("终端自动输入命令", "len", len(command))
		}
		return func() {
			tp.launch.Store(nil)
			tp.starting = false
			if tp.detached.Load() {
				return
			}
			if err != nil {
				tp.err = "终端启动失败: " + err.Error()
				log.Warn("启动终端失败", "err", err)
				return
			}
			tp.t, tp.initCmd = tm, ""
			if tp.rightID == 0 && !a.rightPanelShown() {
				tp.focusIt = true
			}
		}
	})
}

func (a *App) fitTerminal(tp *termPanel, tm *term.Term, cols, rows int) {
	if tm == nil || cols < 4 || rows < 1 {
		return
	}
	if tp.wantC != cols || tp.wantR != rows {
		tp.wantC, tp.wantR, tp.wantAt = cols, rows, kit.Now()
	}
	if tc, tr := tm.Size(); tp.resizing || (tc == cols && tr == rows) {
		return
	}
	if a.win != nil && kit.Since(tp.wantAt) < 90*time.Millisecond {
		a.frameSoon()
		return
	}
	tp.resizing = true
	a.bg("调整终端字符格", func() func() {
		tm.Resize(cols, rows)
		return func() { tp.resizing = false }
	})
}

func (a *App) termPreview(c *ui.Context, tp *termPanel) bool {
	switch tp.preview {
	case "no-project":
		a.paneActionState(c, "打开项目文件夹后可启动终端", "打开文件夹…", a.openAddProject)
	case "error":
		a.paneActionState(c, demo.TermPreviewError, "重试", func() {
			tp.preview, tp.focusIt = "grid", true
			a.redraw()
		})
	case "loading":
		a.paneActionState(c, "正在启动终端…", "取消", func() {
			if tp.rightID != 0 {
				a.endRightTerminal(tp)
				return
			}
			tp.preview = ""
			a.redraw()
		})
	case "grid", "highlights", "reflow", "commands", "sticky":
		a.termPreviewGrid(c, tp)
	default:
		return false
	}
	return true
}

func (a *App) visibleTerminal(tp *termPanel) bool {
	if tp == nil || tp.detached.Load() || !a.wsShown() {
		return false
	}
	if tp.rightID != 0 {
		return tp == a.ide.rightTerm && a.rightPanelShown() && a.ide.rightView == rightViewTerminal
	}
	return a.ide.bottomOpen && a.ide.bottomTab == "term" && len(a.ide.tps) > 0 && a.ide.tpc() == tp
}

func (a *App) trackTerminalFocus(tp *termPanel, body ui.Element) bool {
	if !a.visibleTerminal(tp) {
		return false
	}
	if tp.focusIt {
		body.Focus()
		tp.focusIt = false
	}
	if body.FocusWithin() {
		a.termFocusWithin = tp
	}
	focused := body.Focused()
	if focused {
		a.termFocus = tp
	}
	return focused
}

// realTerminal 画真实终端(项目目录下的登录 shell)。
func (a *App) realTerminal(c *ui.Context, tp *termPanel, key string) {
	t := a.tk
	if runtime.GOOS == "windows" {
		a.measureTermGrid(tp)
	} else if tp.cellW == 0 {
		w, _ := c.MeasureText(10000, ui.Span{Text: "MMMMMMMMMM", Font: termFamily, Size: termFont})
		tp.cellW = w / 10
		if tp.cellW < 4 {
			tp.cellW = 6.9
		}
	}
	const padX, padY = padXTerm, padYTerm
	body := ui.Column(c).Key(key).Grow(1).MinHeight(0).Focusable()
	b := body.Bounds()
	cols := int((b.W - 2*padX) / tp.cellW)
	rows := int((b.H - 2*padY) / termLineH)

	if tp.t == nil && tp.err == "" && !tp.starting && cols >= 4 && rows >= 1 && a.visibleTerminal(tp) {
		a.startTerminal(tp, cols, rows)
	}
	var exited bool
	var why string
	if tp.t != nil {
		exited, why = tp.t.Exited()
	}
	a.fitTerminal(tp, tp.t, cols, rows)
	focused := a.trackTerminalFocus(tp, body)

	var scr *term.Screen
	if tp.t != nil {
		scr = tp.readTermScreen(tp.t)
		if !scr.SyncUntil.IsZero() {
			c.After(max(time.Nanosecond, time.Until(scr.SyncUntil)))
		}
		// 输入法的候选框跟着光标走
		body.TextCaret(ui.Rect{
			X: padX + float32(scr.CursorX)*tp.cellW,
			Y: tp.viewTop + min(max(0, padY+float32(scr.CursorY)*termLineH-tp.scrollY()), max(0, tp.viewH-termLineH)),
			W: tp.cellW, H: termLineH,
		})
	}
	body.HandleInput(func(ev ui.InputEvent) bool { return a.termInput(c, tp, ev) })
	if tp.link != nil && a.termLinkModHeld(tp.hoverMods) {
		body.Cursor(ui.CursorPointer)
	} else {
		body.Cursor(ui.CursorText)
	}
	if !a.termRightClickPastes() {
		a.termMenu(c, body, tp)
	}
	tp.bodyR = b
	body.Children(func() {
		tp.over = tp.over[:0]
		a.termNerdCheck(c, tp)
		if !tp.bellUntil.IsZero() && kit.Since(tp.bellUntil) < 150*time.Millisecond {
			ui.Box(c).Absolute().Fill().Background(t.Ac.Alpha(.14))
		}
		switch {
		case tp.err != "":
			a.paneActionState(c, tp.err, "重试", func() { a.replaceTerminal(tp, "") })
			return
		case tp.starting:
			a.paneActionState(c, "正在启动终端…", "取消", func() {
				if tp.rightID != 0 {
					a.endRightTerminal(tp)
					return
				}
				a.replaceTerminal(tp, "启动已取消")
			})
			return
		case tp.t == nil:
			if tp.waits++; tp.waits < 8 {
				a.redraw() // 第一帧还没量出大小,下一帧再启动
			}
			return
		}
		a.termViewport(c, tp, func() {
			a.paintTerminalScreen(c, tp, scr, focused, exited)
			if exited {
				ui.Row(c).Height(termLineH).Margin(4, 0, 0, 0).Gap(8).AlignItems(ui.Center).TextColor(t.Tx3).Children(func() {
					ui.Text(c, why+" · 按回车重新开始").NoWrap()
				})
			}
		})
		if tp.find.open || !tp.find.closingAt.IsZero() {
			a.termFindBar(c, tp)
			if tp.find.open {
				a.termFindMarks(c, tp, body)
			}
		}
		a.termReturnToBottom(c, tp)
	})
}

func (tp *termPanel) readTermScreen(tm *term.Term) *term.Screen {
	if tp.resizing && tp.scr != nil {
		tp.useTermScreen(tp.scr)
	} else {
		tp.useTermScreen(tm.ViewSnapshot())
	}
	return tp.scr
}

func (tp *termPanel) useTermScreen(screen *term.Screen) {
	previous := tp.scr
	tp.scr = screen
	gridChanged := previous != nil && (previous.Cols != screen.Cols || previous.Rows != screen.Rows || previous.Alt != screen.Alt)
	if gridChanged || (previous != nil && previous.LineBase != screen.LineBase) {
		tp.cmdNav = termCommandNav{}
		tp.cancelSelection()
		tp.sel, tp.link, tp.hoverOn = termSel{}, nil, false
	}
	if tp.st.Y >= tp.st.MaxY || (previous != nil && previous.Alt != screen.Alt) {
		tp.st.Y = math.MaxFloat32
	} else if previous != nil && previous != screen {
		offset := tp.scrollY()
		row := max(0, int((offset-padYTerm)/termLineH))
		if mapped, ok := screen.RowFrom(previous, row); ok {
			tp.st.Y = max(0, offset+float32(mapped-row)*termLineH)
		}
	}
}

func (a *App) paintTerminalScreen(c *ui.Context, tp *termPanel, screen *term.Screen, focused, exited bool) {
	if runtime.GOOS == "windows" {
		a.termGrid(c, tp, screen, focused, exited)
		return
	}
	rowCount := screen.LineCount()
	contentHeight := 2*padYTerm + float32(rowCount)*termLineH
	if exited {
		contentHeight += termLineH + 4
	}
	viewHeight := max(tp.viewH, termLineH)
	offset := clampF(tp.st.Y, 0, max(0, contentHeight-viewHeight))
	first := min(rowCount, max(0, int((offset-padYTerm)/termLineH)-2))
	last := min(rowCount, first+int(viewHeight/termLineH)+6)
	var blocks []term.CmdBlock
	if source := tp.commandSource(); source != nil {
		blocks = source.CommandBlocksIn(screen.LineBase+first, screen.LineBase+last)
	}
	if first > 0 {
		ui.Spacer(c).Height(float32(first) * termLineH).Shrink(0)
	}
	for row := first; row < last; row++ {
		cursor := -1
		if row == screen.CursorY && !screen.CursorHidden && !exited {
			cursor = screen.CursorX
		}
		a.termRow(c, screen.LineAt(row), cursor, focused, tp.cellW, tp.preedit, a.termRowDeco(tp, row, screen.Cols, blocks))
	}
	if last < rowCount {
		ui.Spacer(c).Height(float32(rowCount-last) * termLineH).Shrink(0)
	}
}

func (a *App) termReturnToBottom(c *ui.Context, tp *termPanel) {
	if tp.st.MaxY <= 0 || tp.st.Y >= tp.st.MaxY-8 {
		return
	}
	btn := kit.Btn(c, "↓ 回到底部", kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).Absolute().Right(12).Bottom(10).
		OnClick(func() { tp.st.Y = math.MaxFloat32; a.redraw() })
	tp.addOverlay(btn.Bounds())
}

func (a *App) termViewport(c *ui.Context, tp *termPanel, draw func()) {
	key := "term"
	if tp.rightID != 0 {
		key = "right-term"
	}
	view := ui.Scroll(c).Key(key).Grow(1).MinHeight(0)
	bounds := view.Bounds()
	tp.viewH, tp.viewTop = bounds.H, bounds.Y-tp.bodyR.Y
	a.scrollTermSelection(c, tp)
	kit.ApplyNativeScroll(c, view.TrackScroll(&tp.st), &tp.st, false, true).Children(func() {
		ui.Column(c).Padding(padYTerm, padXTerm).Children(draw)
	})
	a.termStickyHeader(c, tp)
}

// padXTerm 是终端正文左右留白;命令成败点就画在左边这条留白里。
const padXTerm = 10
const padYTerm = 6

func (a *App) replaceTerminal(tp *termPanel, message string) {
	if !a.visibleTerminal(tp) {
		return
	}
	a.detachTerm(tp)
	next := &termPanel{cwd: tp.cwd, cellW: tp.cellW, label: tp.label, err: message, focusIt: message == "", rightID: tp.rightID}
	if tp.rightID != 0 {
		for index, current := range a.ide.rightTerms {
			if current == tp {
				a.ide.rightTerms[index], a.ide.rightTerm = next, next
				break
			}
		}
	} else {
		a.ide.tps[a.ide.tpSel] = next
	}
	a.redraw()
}

// termInput 把窗口输入交给终端:按键走仿真器编码(应用光标键、修饰键),文字与粘贴直接送入。
func (a *App) termInput(c *ui.Context, tp *termPanel, ev ui.InputEvent) bool {
	if !a.visibleTerminal(tp) {
		tp.cancelSelection()
		return false
	}
	if ev.Kind == ui.InputKeyDown && !tp.compose {
		switch {
		case ev.Mods == ui.Cmd && ev.Key == ui.KeyUp:
			if a.moveToTerminalCommand(tp, -1, false) {
				return true
			}
		case ev.Mods == ui.Cmd && ev.Key == ui.KeyDown:
			if a.moveToTerminalCommand(tp, 1, false) {
				return true
			}
		case a.rightPanelBinding.matches(ev):
			if !ev.Repeat {
				a.toggleRightPanel()
			}
			return true
		case a.termFindBinding.matches(ev):
			if !ev.Repeat {
				a.openTerminalFind(tp)
			}
			return true
		case a.termClearBinding.matches(ev) && tp.t != nil:
			if !ev.Repeat {
				tp.t.ClearCmdBlocks()
				tp.t.SendText("\x0c")
			}
			return true
		}
	}
	if tp.selFresh && ev.Button == 0 {
		switch ev.Kind {
		case ui.InputPointerMove:
			if tp.sel.drag {
				a.extendTermSelection(tp, ev.X, ev.Y)
				return true
			}
		case ui.InputPointerUp:
			a.finishTermSelection(c, tp, ev)
			return true
		}
	}
	if ev.Kind == ui.InputPointerDown && ev.Button == 1 && tp.sel.on && !tp.sel.drag && !tp.overlayHit(ev.X, ev.Y) {
		if text := tp.selectedText(); text != "" {
			tp.sel = termSel{}
			log.Info("右键复制终端选区", "len", len(text))
			a.termClip(c, text)
		}
		tp.focusIt = true
		return true
	}
	if tp.t == nil {
		if tp.preview != "grid" && tp.preview != "highlights" && tp.preview != "reflow" && tp.preview != "commands" {
			return false
		}
	} else if exited, _ := tp.t.Exited(); exited {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEnter {
			a.replaceTerminal(tp, "")
			return true
		}
		return false
	}
	switch ev.Kind {
	case ui.InputScroll, ui.InputPointerDown, ui.InputPointerMove, ui.InputPointerUp:
		return a.termPointerInput(tp, ev)
	case ui.InputCommand:
		switch ev.Text {
		case "copy":
			if s := tp.selectedText(); s != "" {
				a.termClip(c, s)
				return true
			}
		case "selectAll":
			tp.selectAll()
			return true
		case "paste":
			if tp.t == nil {
				return false
			}
			a.pasteTerminalClipboard(tp, c.Services())
			return true
		}
		return false
	}
	if tp.t == nil {
		return false
	}
	switch ev.Kind {
	case ui.InputText:
		tp.pend, tp.compose, tp.preedit = ui.KeyUnknown, false, ""
		if s := printable(ev.Text); s != "" {
			tp.sel.on = false
			tp.t.SendText(s)
			return true
		}
	case ui.InputCompose:
		tp.compose, tp.preedit = ev.Text != "", ev.Text
		tp.pend = ui.KeyUnknown
		return true
	case ui.InputKeyDown:
		if runtime.GOOS == "windows" && !tp.compose {
			switch {
			case ev.Key == ui.KeyC && (ev.Mods == ui.Ctrl || ev.Mods == ui.Ctrl|ui.Shift):
				if selected := tp.selectedText(); selected != "" {
					a.termClip(c, selected)
					return true
				}
				if ev.Mods == ui.Ctrl|ui.Shift {
					return true
				}
			case ev.Key == ui.KeyV && (ev.Mods == ui.Ctrl || ev.Mods == ui.Ctrl|ui.Shift):
				a.pasteTerminalClipboard(tp, c.Services())
				return true
			}
		}
		if ev.Mods&ui.Super != 0 && ev.Mods&^ui.Super == 0 && ev.Key == ui.KeyC && !tp.compose {
			// ⌘C 兜底:正常由系统「拷贝」菜单变成 copy 命令;按键直接到达(合成按键、菜单没接管)时,
			// 有选区也要复制。重复复制无副作用,所以不怕和菜单各触发一次;没选区不拦,留给窗口
			if s := tp.selectedText(); s != "" {
				a.termClip(c, s)
				return true
			}
		}
		if ev.Mods&ui.Super != 0 || tp.compose {
			return false // ⌘ 组合留给窗口快捷键;组字期间的按键(回车提交、退格、选词)留给输入法
		}
		if code, text, ok := termKey(ev.Key, ev.Mods); ok {
			tp.sel.on = false
			tp.t.SendKey(code, text, termMods(ev.Mods))
			return true
		}
		if runtime.GOOS != "windows" && ev.Mods&(ui.Ctrl|ui.Alt) == 0 {
			if _, ok := typedChar(ev.Key, false); ok {
				tp.pend, tp.pendSh = ev.Key, ev.Mods&ui.Shift != 0
				a.flushPendLater(tp)
			}
		}
	case ui.InputKeyUp:
		// 系统没给文字事件的打字键(合成按键、个别输入源):按美式键盘补发。组字期间不补。
		if k := tp.pend; k != ui.KeyUnknown && k == ev.Key {
			tp.pend = ui.KeyUnknown
			if !tp.compose {
				if ch, ok := typedChar(k, tp.pendSh); ok {
					tp.t.SendText(string(ch))
					return true
				}
			}
		}
	}
	return false
}

// termClip 在输入事件里把选中的终端文字写进剪贴板并提示。
// 注意:输入回调里的 *ui.Context 不在构建期,它的 WriteClipboard / ReadClipboard 会静默什么都不做
// (复制、粘贴、选择即复制全都因此「没效果」),必须走 c.Services()(窗口级服务,主线程可用)。
func (a *App) termClip(c *ui.Context, s string) {
	c.Services().WriteClipboard(s)
	a.toast = "已复制选中的终端文字"
	a.redraw()
}

// flushPendLater 安排一次超时补发:系统正常会在按键之后立刻给文字事件(清掉 pend);
// 40 ms 后还没来(合成按键、没有文字事件的输入源),就按美式键盘补发这个字符。
func (a *App) flushPendLater(tp *termPanel) {
	tp.pendSeq++
	if a.win == nil {
		return // 测试里没有窗口:靠 KeyUp 补发
	}
	seq := tp.pendSeq
	time.AfterFunc(40*time.Millisecond, func() {
		a.win.Update(func() {
			if !a.visibleTerminal(tp) || tp.t == nil || tp.pend == ui.KeyUnknown || tp.pendSeq != seq || tp.compose {
				return
			}
			k := tp.pend
			tp.pend = ui.KeyUnknown
			if ch, ok := typedChar(k, tp.pendSh); ok {
				tp.t.SendText(string(ch))
			}
		})
	})
}

// typedChar 是美式键盘上某个键(带或不带 Shift)打出的字符。
func typedChar(k ui.Key, shift bool) (rune, bool) {
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		if shift {
			return 'A' + rune(k-ui.KeyA), true
		}
		return 'a' + rune(k-ui.KeyA), true
	case k >= ui.Key0 && k <= ui.Key9:
		if shift {
			return rune(")!@#$%^&*("[k-ui.Key0]), true
		}
		return '0' + rune(k-ui.Key0), true
	}
	pairs := map[ui.Key][2]rune{
		ui.KeySpace: {' ', ' '}, ui.KeyMinus: {'-', '_'}, ui.KeyEqual: {'=', '+'}, ui.KeyComma: {',', '<'},
		ui.KeyPeriod: {'.', '>'}, ui.KeySlash: {'/', '?'}, ui.KeySemicolon: {';', ':'}, ui.KeyQuote: {'\'', '"'},
		ui.KeyBracketLeft: {'[', '{'}, ui.KeyBracketRight: {']', '}'}, ui.KeyBackslash: {'\\', '|'}, ui.KeyBackquote: {'`', '~'},
	}
	if p, ok := pairs[k]; ok {
		if shift {
			return p[1], true
		}
		return p[0], true
	}
	return 0, false
}

// printable 去掉控制字符(回车、退格等由按键事件处理,免得重复发送)。
func printable(s string) string {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	return s
}

func termMods(m ui.Modifiers) uv.KeyMod {
	var o uv.KeyMod
	if m&ui.Shift != 0 {
		o |= uv.ModShift
	}
	if m&ui.Ctrl != 0 {
		o |= uv.ModCtrl
	}
	if m&ui.Alt != 0 {
		if termOptionAsMeta {
			o |= uv.ModMeta
		} else {
			o |= uv.ModAlt
		}
	}
	return o
}

var termSpecial = map[ui.Key]rune{
	ui.KeyEnter: uv.KeyEnter, ui.KeyEscape: uv.KeyEscape, ui.KeyBackspace: uv.KeyBackspace, ui.KeyTab: uv.KeyTab,
	ui.KeyDelete: uv.KeyDelete, ui.KeyInsert: uv.KeyInsert, ui.KeyHome: uv.KeyHome, ui.KeyEnd: uv.KeyEnd,
	ui.KeyPageUp: uv.KeyPgUp, ui.KeyPageDown: uv.KeyPgDown,
	ui.KeyLeft: uv.KeyLeft, ui.KeyRight: uv.KeyRight, ui.KeyUp: uv.KeyUp, ui.KeyDown: uv.KeyDown,
	ui.KeyF1: uv.KeyF1, ui.KeyF2: uv.KeyF2, ui.KeyF3: uv.KeyF3, ui.KeyF4: uv.KeyF4, ui.KeyF5: uv.KeyF5, ui.KeyF6: uv.KeyF6,
	ui.KeyF7: uv.KeyF7, ui.KeyF8: uv.KeyF8, ui.KeyF9: uv.KeyF9, ui.KeyF10: uv.KeyF10, ui.KeyF11: uv.KeyF11, ui.KeyF12: uv.KeyF12,
}

// termKey 决定一个 KeyDown 要不要由这里发给终端:功能键始终发;Ctrl / Alt 与字母、空格组合也发
// (Ctrl-C、Alt-B 等);其余会打出字的按键不处理,等随后的 InputText 事件。
func termKey(k ui.Key, m ui.Modifiers) (code rune, text string, ok bool) {
	if r, found := termSpecial[k]; found {
		return r, "", true
	}
	if m&(ui.Ctrl|ui.Alt) == 0 {
		return 0, "", false
	}
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		return 'a' + rune(k-ui.KeyA), "", true
	case k >= ui.Key0 && k <= ui.Key9:
		return '0' + rune(k-ui.Key0), "", true
	case k == ui.KeySpace:
		return ' ', "", true
	case k == ui.KeyBracketLeft:
		return '[', "", true
	case k == ui.KeyBracketRight:
		return ']', "", true
	case k == ui.KeyBackslash:
		return '\\', "", true
	case k == ui.KeySlash:
		return '/', "", true
	case k == ui.KeyMinus:
		return '-', "", true
	case k == ui.KeyPeriod:
		return '.', "", true
	case k == ui.KeyComma:
		return ',', "", true
	}
	return 0, "", false
}

// ---- 颜色与文字段 ----

var (
	ansiDark = [16]string{"#6e7681", "#ff7b72", "#7ee787", "#e3b341", "#79c0ff", "#d2a8ff", "#76e3ea", "#c9d1d9",
		"#8b949e", "#ffa198", "#56d364", "#f2cc60", "#a5d6ff", "#e2c5ff", "#b3f0ff", "#f0f6fc"}
	ansiLight = [16]string{"#24292f", "#cf222e", "#1a7f37", "#9a6700", "#0969da", "#8250df", "#1b7c83", "#6e7781",
		"#57606a", "#a40e26", "#2da44e", "#bf8700", "#218bff", "#a475f9", "#3192aa", "#8c959f"}
)

// ansiColor 把调色板索引换成颜色:0-15 跟随深浅色主题,16-231 是 6×6×6 色立方,232-255 是灰阶。
func ansiColor(dark bool, i uint8) ui.Color {
	switch {
	case i < 16:
		if dark {
			return ui.Hex(ansiDark[i])
		}
		return ui.Hex(ansiLight[i])
	case i < 232:
		n := int(i) - 16
		lv := func(v int) uint8 {
			if v == 0 {
				return 0
			}
			return uint8(55 + v*40)
		}
		return ui.RGB(lv(n/36), lv(n/6%6), lv(n%6))
	default:
		g := uint8(8 + (int(i)-232)*10)
		return ui.RGB(g, g, g)
	}
}

// termColor 解析一个终端颜色;默认色返回 def。
func termColor(t *theme.Tokens, c term.Color, def ui.Color) ui.Color {
	switch c.Kind {
	case 1:
		return ansiColor(t.Dark(), c.Idx)
	case 2:
		return ui.RGB(c.R, c.G, c.B)
	}
	return def
}

// termRow 画一行:先是每段的背景色块(绝对定位,按列对齐,整行高度),再是文字,最后是光标块。
// 背景不用文字片段自带的 Background(它只贴着字形,上下有缝,反色整行的状态栏会很难看)。
func (a *App) termRow(c *ui.Context, ln term.Line, cx int, focused bool, cellW float32, preedit string, deco rowDeco) {
	t := a.tk
	ui.Row(c).Height(termLineH).Shrink(0).AlignItems(ui.Center).Children(func() {
		col := 0
		for _, r := range ln {
			w := r.Columns()
			if bg, ok := runBackground(t, r); ok {
				ui.Box(c).Absolute().Left(float32(col)*cellW).Top(0).Size(float32(w)*cellW, termLineH).Background(bg)
			}
			col += w
		}
		// 选区 / 搜索命中 / 链接下划线盖在背景之上、文字之下
		if deco.sel[1] > deco.sel[0] {
			ui.Box(c).Absolute().Left(float32(deco.sel[0])*cellW).Top(0).Size(float32(deco.sel[1]-deco.sel[0])*cellW, termLineH).Background(t.Ac.Alpha(.32))
		}
		if deco.cmd != 0 {
			// 命令成败点:画在行首留白处(不压提示符),悬停写退出码,点击复制这条命令的输出
			col, tip := t.Ok, "命令成功 · 点击复制输出"
			if deco.cmd < 0 {
				col, tip = t.Err, "命令失败(退出码 "+itoa(deco.cmdExit)+")· 点击复制输出"
			}
			ui.ButtonBase(c.Key("cmdmark")).Absolute().Left(-padXTerm).Top(0).Size(padXTerm, termLineH).Padding(0).
				Tooltip(tip).OnClick(func() {
				if deco.cmdCopy != nil {
					deco.cmdCopy()
				}
			}).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(col)
			})
		}
		for _, h := range deco.hits {
			col := t.Warn.Alpha(.38)
			if h.cur {
				col = t.Ac.Alpha(.62)
			}
			ui.Box(c).Absolute().Left(float32(h.c0)*cellW).Top(1).Size(float32(h.c1-h.c0)*cellW, termLineH-2).Radius(2).Background(col)
		}
		if deco.link[1] > deco.link[0] {
			ui.Box(c).Absolute().Left(float32(deco.link[0])*cellW).Top(termLineH-3).Size(float32(deco.link[1]-deco.link[0])*cellW, 1).Background(t.Ac)
		}
		// 文字也放进绝对层:库里绝对定位元素画在同级流内元素之上,不放进来的话
		// 不透明的背景块(反色、带背景色的输出)会把字整个盖住
		if !lineHasWide(ln) {
			ui.Row(c).Absolute().Left(0).Top(0).Height(termLineH).AlignItems(ui.Center).Children(func() {
				ui.RichText(c, termSpans(t, ln)...).NoWrap()
			})
		} else {
			// 含宽字符(中日韩 / 全角):字体里 CJK 的步进是 1em,而格子里占 2 格(1.2em),
			// 整行流式排版会越排越偏,光标 / 选区 / 背景都对不上。所以按格子逐段定位:
			// 窄字符连成一段,每个宽字符单独一段,都落在 列 × 格宽 上。
			for _, sg := range termSegments(t, ln) {
				ui.Row(c).Absolute().Left(float32(sg.col) * cellW).Top(0).Height(termLineH).AlignItems(ui.Center).Children(func() {
					ui.RichText(c, sg.span).NoWrap()
				})
			}
		}
		if cx >= 0 && preedit != "" { // 输入法组字:盖在光标处,带下划线
			ui.RichText(c, ui.Span{Text: preedit, Font: termFamily, Size: termFont, Color: t.Tx1, Underline: true}).NoWrap().
				Absolute().Left(float32(cx) * cellW).Top(0).Height(termLineH).Background(t.Raised)
		} else if cx >= 0 {
			bg := t.Tx1
			if !focused {
				bg = ui.RGBA(t.Tx1.R, t.Tx1.G, t.Tx1.B, a.termCursorIdleOpacity())
			} else {
				bg = ui.RGBA(t.Tx1.R, t.Tx1.G, t.Tx1.B, 0.55)
			}
			blink := a.prefs.Bool("term.blink", true) && focused
			cur := ui.Box(c).Absolute().Left(float32(cx) * cellW)
			switch a.prefs.Int("term.cursor", 0) {
			case 1: // 竖线
				cur.Top(1).Size(2, termLineH-2)
			case 2: // 下划线
				cur.Top(termLineH-3).Size(cellW, 2)
			default: // 块
				cur.Top(0).Size(cellW, termLineH)
			}
			cur.Background(bg)
			if blink && !a.cursorBlinkOn() { // 闪烁:前半周期亮,后半周期暗
				cur.Opacity(.12)
			}
		}
	})
}

// runBackground 是一段的背景色(反色时取前景);默认背景返回 false。
func runBackground(t *theme.Tokens, r term.Run) (ui.Color, bool) {
	if r.Reverse {
		return termColor(t, r.Fg, t.Tx1), true
	}
	if r.Bg.Kind == 0 {
		return ui.Color{}, false
	}
	return termColor(t, r.Bg, ui.Color{}), true
}

func runForeground(t *theme.Tokens, r term.Run) ui.Color {
	fg := termColor(t, r.Fg, t.Tx1)
	if r.Reverse { // 反色:前景取原背景(默认背景用面板底色)
		fg = termColor(t, r.Bg, t.BG)
	}
	if r.Dim {
		fg = fg.Alpha(.6)
	}
	return fg
}

// runSpan 是一段样式对应的富文本片段(只管文字与前景色)。text 可以是这一段的一部分。
func runSpan(t *theme.Tokens, r term.Run, text string) ui.Span {
	if r.Conceal {
		text = strings.Repeat(" ", ansi.StringWidth(text))
		r.Underline, r.Strike = false, false
	}
	sp := ui.Span{Text: text, Font: termFamily, Size: termFont, Color: runForeground(t, r),
		Italic: r.Italic, Underline: r.Underline, Strikethrough: r.Strike, Features: termFontFeats}
	if r.Bold {
		sp.Weight = 700
	} else if termBaseWeight > 0 {
		sp.Weight = termBaseWeight
	}
	return sp
}

// lineHasWide 这一行有没有占 2 格的字符。
func lineHasWide(ln term.Line) bool {
	for _, r := range ln {
		for _, width := range r.Cells() {
			if width > 1 {
				return true
			}
		}
	}
	return false
}

// rowSeg 是落在固定列上的一小段文字。
type rowSeg struct {
	col  int
	span ui.Span
}

// termSegments 把一行切成「窄字符连续段 + 单个宽字符」,每段带起始列。零宽字符(组合符)并进前一段。
func termSegments(t *theme.Tokens, ln term.Line) []rowSeg {
	var out []rowSeg
	col := 0
	for _, r := range ln {
		var cur strings.Builder
		curCol := col
		flush := func() {
			if cur.Len() > 0 {
				out = append(out, rowSeg{col: curCol, span: runSpan(t, r, cur.String())})
				cur.Reset()
			}
		}
		for cluster, w := range r.Cells() {
			switch {
			case w == 0: // 组合符 / 变体选择符:跟着前一个字
				cur.WriteString(cluster)
			case w >= 2:
				flush()
				out = append(out, rowSeg{col: col, span: runSpan(t, r, cluster)})
				col += w
				curCol = col
			default:
				if cur.Len() == 0 {
					curCol = col
				}
				cur.WriteString(cluster)
				col += w
			}
		}
		flush()
	}
	return out
}

// termSpans 把一行的样式段变成富文本片段(只管文字与前景色)。
func termSpans(t *theme.Tokens, ln term.Line) []ui.Span {
	out := make([]ui.Span, 0, len(ln)+1)
	for _, r := range ln {
		out = append(out, runSpan(t, r, r.Text))
	}
	if len(out) == 0 {
		out = append(out, ui.Span{Text: " ", Font: termFamily, Size: termFont})
	}
	return out
}

// addOverlay 登记一个画在正文上的控件区域(窗口坐标,存成相对正文的)。
func (tp *termPanel) addOverlay(r ui.Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	tp.over = append(tp.over, ui.Rect{X: r.X - tp.bodyR.X, Y: r.Y - tp.bodyR.Y, W: r.W, H: r.H})
}

// overlayHit 判断正文内坐标 (x, y) 是否落在某个覆盖控件上。
func (tp *termPanel) overlayHit(x, y float32) bool {
	for _, r := range tp.over {
		if x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H {
			return true
		}
	}
	return false
}

// cursorBlinkPeriod 光标亮 / 暗各占多久。
const cursorBlinkPeriod = 550 * time.Millisecond

// cursorBlinkOn 光标此刻是否该亮,并只在下一次切换的那一刻请求一帧。
// 以前用 Loop 动画,整个界面每帧(60 fps)重建一遍,空闲时 CPU 常年 10%;改成离散切换后空闲时每秒只出两帧。
func (a *App) cursorBlinkOn() bool {
	now := time.Now()
	ms := now.UnixMilli()
	per := cursorBlinkPeriod.Milliseconds()
	on := (ms/per)%2 == 0
	if a.win != nil && !a.blinkPending {
		a.blinkPending = true
		wait := time.Duration(per-ms%per) * time.Millisecond
		time.AfterFunc(wait+time.Millisecond, func() {
			a.win.Update(func() { a.blinkPending = false })
		})
	}
	return on
}
