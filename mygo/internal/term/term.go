// Package term 是内置终端的内核(与界面无关):用伪终端(PTY)起用户的 shell,输出交给
// VT 仿真器(charmbracelet/x/vt)解析成字符网格,界面只读「快照」、把按键编码后写回。
//
// 并发模型:读 PTY 的 goroutine 把字节喂给仿真器并通知界面重绘(合并成约 60 fps);
// 仿真器自己产生的应答(光标位置报告、按键编码)由另一个 goroutine 写回 PTY;
// 界面线程只调 Snapshot / Resize / 输入方法。快照按「画面版本号」缓存,没变化就不重建。
package term

import (
	"fmt"
	"image/color"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"

	"gode/internal/diag"
	"gode/internal/product"
)

var log = diag.L("term")

// ScrollbackLines 是保留的历史行数。
const ScrollbackLines = 5000

// Options 是起一个终端的参数。
type Options struct {
	Shell       string      // 空 = 用系统默认 Shell
	Cwd         string      // 工作目录
	Cols, Rows  int         // 初始大小(字符数)
	Env         []string    // 额外环境变量(KEY=VALUE)
	Scrollback  int         // 历史行数;0 = ScrollbackLines
	LoginShell  bool        // 以登录 shell 启动(-l),默认 true
	Integration bool        // 启用 shell 集成(OSC 133);zsh 经启动文件静默注入,见 Term.Integrated
	ShellArgs   []string    // 追加给 shell 的参数(在 -l 等之后)
	Notify      func()      // 画面变化 / 进程退出时调用(任意 goroutine,已合并节流)
	OnBell      func()      // BEL 字符回调(任意 goroutine)
	FG, BG      color.Color // 终端默认前景 / 背景色(= 当前主题):程序用 OSC 10 / 11 查询时据此回答,OpenCode 等靠它判断深浅色;nil = 不设
	Dark        bool        // 当前主题是否深色(写进 COLORFGBG)
}

// Term 是一个运行中(或已退出)的终端。
type Term struct {
	em       *vt.SafeEmulator
	ptmx     terminalPTY
	readDone chan struct{}

	notify  func()
	pending atomic.Bool // 已有一次待发的通知
	ver     atomic.Uint64

	mu       sync.Mutex
	cols     int
	rows     int
	title    string
	exited   bool
	exitText string
	closed   bool
	cache    *Screen
	cacheVer uint64
	cacheSB  int

	mouseModes  atomic.Uint32 // 鼠标上报模式是否开启(见 mouse.go)
	cmdRunning  atomic.Bool   // OSC 133:命令是否在运行
	cmdBlocks   []CmdBlock    // 命令块装饰(行号 + 成败)
	blockScroll int           // 上次记块时的回看行数,变小说明被清掉了
	integrated  bool          // 集成已随 shell 启动文件静默注入(不需要再往终端里敲命令)
}

type terminalPTY interface {
	io.ReadWriteCloser
	resize(cols, rows int) error
	wait() (int, error)
	finish(readDone <-chan struct{})
	pid() int
}

// Integrated 报告 shell 集成是否已在启动时注入;为 false 时调用方可退回 IntegrationCmd。
func (t *Term) Integrated() bool { return t.integrated }

// Start 启动终端与其 Shell。
func Start(o Options) (*Term, error) {
	started := time.Now()
	defer diag.SpanSlow("term", "启动终端", 250*time.Millisecond)()
	if o.Cols < 2 {
		o.Cols = 80
	}
	if o.Rows < 1 {
		o.Rows = 24
	}
	shell := o.Shell
	if shell == "" {
		shell = DefaultShell()
	}
	env := environ(append(append([]string{}, o.Env...), colorFgBg(o.Dark)))
	ptmx, integrated, err := startPTY(shell, o, env)
	if err != nil {
		return nil, err
	}
	scroll := o.Scrollback
	if scroll <= 0 {
		scroll = ScrollbackLines
	}
	t := &Term{em: vt.NewSafeEmulator(o.Cols, o.Rows), ptmx: ptmx, readDone: make(chan struct{}), notify: o.Notify, cols: o.Cols, rows: o.Rows, integrated: integrated}
	t.em.SetScrollbackSize(scroll)
	t.SetColors(o.FG, o.BG)
	onBell := o.OnBell
	cb := vt.Callbacks{
		Title: t.setTitle,
		Bell: func() {
			if onBell != nil {
				onBell()
			}
		},
	}
	cb.EnableMode = func(m ansi.Mode) { t.onMouseMode(m, true) }
	cb.DisableMode = func(m ansi.Mode) { t.onMouseMode(m, false) }
	t.em.SetCallbacks(cb)
	t.installShellIntegration(shell)
	log.Info("终端已启动", "shell", shell, "cwd", o.Cwd, "pid", ptmx.pid(), "size", fmt.Sprintf("%dx%d", o.Cols, o.Rows))
	diag.PerfLog("term", "子进程启动", "kind", "terminal", "pid", ptmx.pid(), "shell", shell)

	go t.readLoop()
	go t.replyLoop()
	go t.waitLoop(started)
	return t, nil
}

// environ 给子进程的环境:继承当前环境,补上终端标识与 UTF-8 语言,再叠加额外变量。
func environ(extra []string) []string {
	env := os.Environ()
	sameKey := func(entry, key string) bool {
		name, _, found := strings.Cut(entry, "=")
		return found && (name == key || (runtime.GOOS == "windows" && strings.EqualFold(name, key)))
	}
	set := func(k, v string) {
		for i, e := range env {
			if sameKey(e, k) {
				env[i] = k + "=" + v
				return
			}
		}
		env = append(env, k+"="+v)
	}
	has := func(k string) bool {
		for _, e := range env {
			if sameKey(e, k) {
				return true
			}
		}
		return false
	}
	set("TERM", "xterm-256color")
	set("COLORTERM", "truecolor")
	set("TERM_PROGRAM", product.Name)
	if runtime.GOOS != "windows" && !has("LANG") && !has("LC_ALL") {
		set("LANG", "en_US.UTF-8")
	}
	for _, kv := range extra {
		if k, v, ok := strings.Cut(kv, "="); ok {
			set(k, v)
		}
	}
	return env
}

// readLoop 把 shell 的输出喂给仿真器。
func (t *Term) readLoop() {
	defer diag.Recover("term.read")
	defer close(t.readDone)
	buf := make([]byte, 32*1024)
	output := oscTitleStream{terminal: t}
	for {
		n, err := t.ptmx.Read(buf)
		if n > 0 {
			output.write(buf[:n])
			t.ver.Add(1)
			t.poke()
		}
		if err != nil {
			return // 子进程退出或终端已关(EIO / 已关闭)
		}
	}
}

// replyLoop 把仿真器要发给 shell 的字节(按键编码、光标位置报告等应答)写回 PTY。
func (t *Term) replyLoop() {
	defer diag.Recover("term.reply")
	defer t.closeReplies()
	buf := make([]byte, 4096)
	for {
		n, err := t.em.Read(buf)
		if n > 0 {
			if _, werr := t.ptmx.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// waitLoop 等 shell 退出并记下结果。
func (t *Term) waitLoop(started time.Time) {
	defer diag.Recover("term.wait")
	code, err := t.ptmx.wait()
	t.closeReplies()
	t.ptmx.finish(t.readDone)
	t.mu.Lock()
	t.exited = true
	switch {
	case t.closed:
		t.exitText = ""
	case err != nil:
		t.exitText = "进程已结束:" + err.Error()
	default:
		t.exitText = fmt.Sprintf("进程已结束(退出码 %d)", code)
	}
	text := t.exitText
	t.mu.Unlock()
	log.Info("终端进程退出", "pid", t.ptmx.pid(), "code", code, "result", text, "耗时", time.Since(started))
	t.ver.Add(1)
	t.poke()
}

// poke 通知界面重绘;16 ms 内的多次变化合并成一次。
func (t *Term) poke() {
	if t.notify == nil || !t.pending.CompareAndSwap(false, true) {
		return
	}
	time.AfterFunc(16*time.Millisecond, func() {
		t.pending.Store(false)
		t.notify()
	})
}

// Exited 进程是否已结束,以及结束说明。
func (t *Term) Exited() (bool, string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.exited, t.exitText
}

// Title 是程序用 OSC 设置的标题(shell 通常设成当前目录或命令)。
func (t *Term) Title() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.title
}

func (t *Term) setTitle(title string) {
	t.mu.Lock()
	t.title = title
	t.mu.Unlock()
}

// Size 当前字符网格大小。
func (t *Term) Size() (cols, rows int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cols, t.rows
}

// Resize 改大小:通知内核(shell 收到 SIGWINCH)并重排仿真器画面。
func (t *Term) Resize(cols, rows int) {
	if cols < 2 || rows < 1 {
		return
	}
	t.mu.Lock()
	if t.closed || (cols == t.cols && rows == t.rows) {
		t.mu.Unlock()
		return
	}
	t.cols, t.rows = cols, rows
	t.mu.Unlock()
	if err := t.ptmx.resize(cols, rows); err != nil && err != io.ErrClosedPipe {
		log.Debug("调整终端尺寸失败", "err", err, "cols", cols, "rows", rows)
	}
	t.em.Resize(cols, rows)
	t.ver.Add(1)
}

// SendKey 发一个按键(仿真器按当前模式编码:应用光标键、修饰键等)。
func (t *Term) SendKey(code rune, text string, mod uv.KeyMod) {
	t.em.SendKey(uv.KeyPressEvent{Code: code, Text: text, Mod: mod})
}

// SendText 发一段文字(输入法提交、普通字符)。
func (t *Term) SendText(s string) { t.em.SendText(s) }

// Paste 粘贴:程序开了括号粘贴模式时会加首尾标记。
func (t *Term) Paste(s string) { t.em.Paste(s) }

// Interrupt 向前台进程发 Ctrl-C。
func (t *Term) Interrupt() { t.SendKey('c', "", uv.ModCtrl) }

// Close 结束 shell(整个进程组,免得留下孤儿进程)并释放资源。可重复调用。
func (t *Term) Close() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	t.mu.Unlock()
	t.closeReplies()
	_ = t.ptmx.Close()
	log.Info("终端已关闭")
}

func (t *Term) closeReplies() {
	// 不调仿真器的 Close(它改 closed 字段,与应答 goroutine 里读它构成数据竞争):
	// 直接关输入管道,应答 goroutine 读到 EOF 就退出。
	if pw, ok := t.em.InputPipe().(*io.PipeWriter); ok {
		_ = pw.CloseWithError(io.EOF)
	}
}

// ---- 快照 ----

// Color 是一个终端颜色。Kind:0 默认色(界面用主题色)/ 1 调色板索引(0-15 用主题的 ANSI 色)/ 2 真彩色。
type Color struct {
	Kind    uint8
	Idx     uint8
	R, G, B uint8
}

// Run 是一行里样式相同的一段文字。
type Run struct {
	Text      string
	Fg, Bg    Color
	Bold      bool
	Dim       bool
	Italic    bool
	Underline bool
	Reverse   bool
	Strike    bool
	Conceal   bool
	columns   int
	cells     []runCell
}

// Line 是一行(尾部空白已去掉)。
type Line []Run

// Screen 是某一刻的画面:历史行 + 当前屏幕。
type Screen struct {
	Lines        []Line
	Cols, Rows   int
	LineBase     int // Lines[0] 在全局历史里的绝对行号
	ScreenTop    int // Lines 里当前屏幕第一行的下标(之前是历史)
	CursorX      int
	CursorY      int // 相对 Lines 的行下标
	CursorHidden bool
	Alt          bool // 备用屏幕(vim / less / htop 等全屏程序)
	Ver          uint64
}

// Snapshot 取画面;history 是最多带上的历史行数(备用屏幕下不带)。画面没变且参数相同时复用上次的结果。
func (t *Term) Snapshot(history int) *Screen {
	ver := t.ver.Load()
	t.mu.Lock()
	if t.cache != nil && t.cacheVer == ver && t.cacheSB == history {
		s := t.cache
		t.mu.Unlock()
		return s
	}
	cols, rows := t.cols, t.rows
	t.mu.Unlock()

	s := &Screen{Cols: cols, Rows: rows, Ver: ver, Alt: t.em.IsAltScreen()}
	if !s.Alt && history > 0 {
		n := t.em.ScrollbackLen()
		from := max(0, n-history)
		s.LineBase = from
		for y := from; y < n; y++ {
			s.Lines = append(s.Lines, t.line(cols, func(x int) *uv.Cell { return t.em.ScrollbackCellAt(x, y) }))
		}
	}
	s.ScreenTop = len(s.Lines)
	for y := 0; y < rows; y++ {
		y := y
		s.Lines = append(s.Lines, t.line(cols, func(x int) *uv.Cell { return t.em.CellAt(x, y) }))
	}
	pos := t.em.CursorPosition()
	s.CursorX, s.CursorY = pos.X, s.ScreenTop+pos.Y
	s.CursorHidden = t.em.CursorHidden()

	t.mu.Lock()
	t.cache, t.cacheVer, t.cacheSB = s, ver, history
	t.mu.Unlock()
	return s
}

// line 把一行格子合并成样式段;尾部的默认样式空格去掉(但光标所在列由界面另画)。
func (t *Term) line(cols int, at func(x int) *uv.Cell) Line {
	var out Line
	var cur Run
	var sb strings.Builder
	var columns int
	var cells []runCell
	flush := func() {
		if sb.Len() > 0 {
			run := cur
			run.Text, run.columns, run.cells = sb.String(), columns, cells
			out = append(out, run)
			sb.Reset()
			columns, cells = 0, nil
		}
	}
	for x := 0; x < cols; {
		c := at(x)
		var r Run
		text := " "
		width := 1
		if c != nil {
			width = max(1, min(c.Width, cols-x))
			if c.Content != "" {
				text = c.Content
			}
			r = runOf(c.Style)
		}
		if sb.Len() > 0 && !sameStyle(cur, r) {
			flush()
		}
		cur = r
		if width != 1 || len(text) != 1 {
			cells = append(cells, runCell{start: sb.Len(), end: sb.Len() + len(text), width: width})
		}
		sb.WriteString(text)
		columns += width
		x += width
	}
	flush()
	// 去掉尾部只有空格的默认样式段
	for len(out) > 0 {
		last := &out[len(out)-1]
		if last.Bg.Kind != 0 || last.Reverse || last.Underline || last.Strike {
			break
		}
		start := 0
		if count := len(last.cells); count > 0 {
			start = last.cells[count-1].end
		}
		end := start + len(strings.TrimRight(last.Text[start:], " "))
		if end == 0 {
			out = out[:len(out)-1]
			continue
		}
		last.columns -= len(last.Text) - end
		last.Text = last.Text[:end]
		break
	}
	return out
}

func sameStyle(a, b Run) bool {
	return a.Fg == b.Fg && a.Bg == b.Bg && a.Bold == b.Bold && a.Dim == b.Dim && a.Italic == b.Italic &&
		a.Underline == b.Underline && a.Reverse == b.Reverse && a.Strike == b.Strike && a.Conceal == b.Conceal
}

func runOf(s uv.Style) Run {
	return Run{
		Fg: colorOf(s.Fg), Bg: colorOf(s.Bg),
		Bold: s.Attrs&uv.AttrBold != 0, Dim: s.Attrs&uv.AttrFaint != 0, Italic: s.Attrs&uv.AttrItalic != 0,
		Reverse: s.Attrs&uv.AttrReverse != 0, Strike: s.Attrs&uv.AttrStrikethrough != 0,
		Conceal: s.Attrs&uv.AttrConceal != 0, Underline: s.Underline != uv.UnderlineNone,
	}
}

func colorOf(c color.Color) Color {
	switch v := c.(type) {
	case nil:
		return Color{}
	case ansi.BasicColor:
		return Color{Kind: 1, Idx: uint8(v)}
	case ansi.IndexedColor:
		return Color{Kind: 1, Idx: uint8(v)}
	}
	r, g, b, _ := c.RGBA()
	return Color{Kind: 2, R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8)}
}

// colorFgBg 是 COLORFGBG 环境变量(「前景;背景」的 ANSI 色号):深色 15;0,浅色 0;15。
// 不会查 OSC 11 的程序(vim、早期 CLI)靠它判断深浅。
func colorFgBg(dark bool) string {
	if dark {
		return "COLORFGBG=15;0"
	}
	return "COLORFGBG=0;15"
}

// SetColors 设置终端的默认前景 / 背景色(换主题时再调一次):程序发 OSC 10 / 11 查询时仿真器据此应答。
// nil 的一项保持不变。
func (t *Term) SetColors(fg, bg color.Color) {
	if fg != nil {
		t.em.SetDefaultForegroundColor(fg)
	}
	if bg != nil {
		t.em.SetDefaultBackgroundColor(bg)
	}
}
