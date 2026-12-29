package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
	"gode/internal/workspace"
)

const (
	largePageBytes = 256 << 10
	largePageLines = 512
	largeScanBytes = 64 << 10
)

type largePos struct {
	off  int64
	line int
}

type largePage struct {
	at, next largePos
	last     int
	size     int64
	editor   *editor.State
	match    largePos
	query    string
}

type largeRequest struct {
	at    largePos
	line  int
	query string
	back  bool
}

type largeRead struct{ cancel context.CancelFunc }

type largeText struct {
	page             largePage
	history          []largePos
	task             *largeRead
	last             largeRequest
	query, jump, err string
}

func (tab *ideTab) cancelLargeRead() {
	if tab.large != nil && tab.large.task != nil {
		tab.large.task.cancel()
		tab.large.task = nil
	}
}

func (a *App) openLargeText(tab *ideTab) {
	viewLog.Info("分页只读查看", "path", tab.path)
	tab.viewer, tab.err, tab.large = "large", "", &largeText{}
	a.readLargePage(tab, largeRequest{at: largePos{line: 1}})
}

func (a *App) readLargePage(tab *ideTab, req largeRequest) {
	tab.cancelLargeRead()
	ctx, cancel := context.WithCancel(context.Background())
	task := &largeRead{cancel}
	v, fs, path := tab.large, a.ide.fs, tab.path
	v.task, v.last, v.err = task, req, ""
	a.bg("读取大文本", func() func() {
		defer diag.SpanSlow("viewer", "读取大文本", 200*time.Millisecond, "path", path)()
		pg, err := loadLargePage(ctx, fs, path, req)
		return func() {
			if a.ide.fs != fs || tab.large != v || v.task != task {
				return
			}
			tab.cancelLargeRead()
			if err != nil {
				v.err = err.Error()
				viewLog.Debug("读取大文本未完成", "err", err)
				return
			}
			if req.back && len(v.history) > 0 {
				v.history = v.history[:len(v.history)-1]
			} else if v.page.editor != nil && pg.at != v.page.at {
				v.history = append(v.history, v.page.at)
				if len(v.history) > 64 {
					copy(v.history, v.history[1:])
					v.history = v.history[:64]
				}
			}
			v.page = pg
		}
	})
}

func loadLargePage(ctx context.Context, fs workspace.FS, path string, req largeRequest) (largePage, error) {
	var src io.ReaderAt
	var size int64
	if diskBacked(fs, path) {
		name := fs.Abs(path)
		st, err := os.Stat(name)
		if err != nil {
			return largePage{}, err
		}
		if !st.Mode().IsRegular() {
			return largePage{}, errors.New("请选择普通文本文件")
		}
		f, err := os.Open(name)
		if err != nil {
			return largePage{}, err
		}
		defer f.Close()
		src, size = f, st.Size()
	} else {
		raw, err := fs.Read(path)
		if err != nil {
			return largePage{}, err
		}
		src, size = strings.NewReader(raw), int64(len(raw))
	}
	at := req.at
	if at.line < 1 {
		at.line = 1
	}
	if req.line > 0 {
		var err error
		at, err = seekLargeLine(ctx, src, size, req.line)
		if err != nil {
			return largePage{}, err
		}
	}
	match := largePos{off: -1}
	if req.query != "" {
		var err error
		at, match, err = findLargeText(ctx, src, size, at, req.query)
		if err != nil {
			return largePage{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return largePage{}, err
	}
	if at.off > size {
		return largePage{}, errors.New("文件已缩短，请跳到第 1 行重新读取")
	}
	b := make([]byte, min(largePageBytes+1, size-at.off))
	n, err := src.ReadAt(b, at.off)
	if err != nil && !errors.Is(err, io.EOF) {
		return largePage{}, err
	}
	b = largeTextPrefix(b[:n], largePageBytes)
	lines, end := scanLargeLines(b, largePageLines)
	if lines == largePageLines {
		b = b[:end]
	}
	if at.off+int64(len(b)) < size && len(b) > 0 && !utf8.Valid(b) {
		// 仅退回页尾未读完整的 UTF-8 字符；非法字节仍会报告失败。
		for tail := 1; tail < utf8.UTFMax && tail < len(b); tail++ {
			cut := len(b) - tail
			if !utf8.FullRune(b[cut:]) && utf8.Valid(b[:cut]) {
				b = b[:cut]
				break
			}
		}
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return largePage{}, errors.New("这一页不是有效的 UTF-8 文本")
	}
	next := largePos{off: at.off + int64(len(b)), line: at.line + lines}
	last := next.line
	if len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		last--
	}
	text := string(b)
	bom := 0
	if at.off == 0 && strings.HasPrefix(text, "\ufeff") {
		bom = len("\ufeff")
		text = text[bom:]
	}
	state := &editor.State{Buffer: editor.NewBuffer(text), ReadOnly: true}
	if match.off >= at.off && match.off+int64(len(req.query)) <= next.off {
		from := len(normEOL(string(b[bom:max(int64(bom), match.off-at.off)])))
		to := from + len(normEOL(req.query))
		state.Select(from, to)
	}
	return largePage{at: at, next: next, last: max(at.line, last), size: size, editor: state, match: match, query: req.query}, nil
}

// largeTextPrefix 截取可处理的前缀。窥读下一字节，避免拆开 CRLF。
func largeTextPrefix(b []byte, limit int) []byte {
	end := min(limit, len(b))
	if end > 0 && end < len(b) && b[end-1] == '\r' && b[end] == '\n' {
		end--
	}
	return b[:end]
}

// scanLargeLines 返回换行次数和最后一个换行后的字节位置。
func scanLargeLines(b []byte, limit int) (lines, end int) {
	for i := 0; i < len(b) && lines < limit; i++ {
		if b[i] == '\n' || b[i] == '\r' && (i+1 == len(b) || b[i+1] != '\n') {
			lines, end = lines+1, i+1
		}
	}
	return lines, end
}

func seekLargeLine(ctx context.Context, src io.ReaderAt, size int64, line int) (largePos, error) {
	pos := largePos{line: 1}
	if line == 1 {
		return pos, nil
	}
	b := make([]byte, largeScanBytes+1)
	for pos.off < size {
		if err := ctx.Err(); err != nil {
			return pos, err
		}
		n, err := src.ReadAt(b, pos.off)
		if err != nil && !errors.Is(err, io.EOF) {
			return pos, err
		}
		if n == 0 {
			break
		}
		chunk := largeTextPrefix(b[:n], largeScanBytes)
		lines, end := scanLargeLines(chunk, line-pos.line)
		pos.line += lines
		if pos.line == line {
			pos.off += int64(end)
			return pos, nil
		}
		pos.off += int64(len(chunk))
	}
	return pos, errors.New("行号超出文件范围")
}

func findLargeText(ctx context.Context, src io.ReaderAt, size int64, from largePos, query string) (largePos, largePos, error) {
	if len(query) > 4096 {
		return from, largePos{}, errors.New("请缩短查找词")
	}
	key := []byte(query)
	b := make([]byte, largeScanBytes+len(key))
	lineStart := from
	for from.off < size {
		if err := ctx.Err(); err != nil {
			return from, largePos{}, err
		}
		n, err := src.ReadAt(b, from.off)
		if err != nil && !errors.Is(err, io.EOF) {
			return from, largePos{}, err
		}
		i := bytes.Index(b[:n], key)
		advance := min(largeScanBytes, n-len(key)+1)
		if i >= 0 {
			advance = i
		}
		if advance < 0 {
			break
		}
		prefix := largeTextPrefix(b[:n], advance)
		lines, end := scanLargeLines(prefix, len(prefix))
		after := from.line + lines
		if end > 0 {
			lineStart = largePos{off: from.off + int64(end), line: after}
		}
		if i >= 0 {
			match := largePos{off: from.off + int64(i), line: after}
			if match.off-lineStart.off+int64(len(key)) > largePageBytes {
				lineStart = match
			}
			return lineStart, match, nil
		}
		if len(prefix) == 0 {
			break
		}
		from = largePos{off: from.off + int64(len(prefix)), line: after}
	}
	return from, largePos{}, errors.New("从当前位置到文件末尾没有找到匹配")
}

func (a *App) largeTextView(c *ui.Context, tab *ideTab) {
	v, t := tab.large, a.tk
	pg := &v.page
	a.viewerBar(c, func() {
		kit.Tag(c, "只读", kit.KNeutral)
		if pg.editor != nil {
			ui.Text(c, "第 "+itoa(pg.at.line)+"–"+itoa(pg.last)+" 行").TextColor(t.Tx3).FontSize(theme.FsCap)
		}
	}, func() {
		kit.Btn(c, "上一页", kit.BtnOpt{Small: true, Disabled: pg.at.off == 0}).OnClick(func() {
			if n := len(v.history); n > 0 {
				a.readLargePage(tab, largeRequest{at: v.history[n-1], back: true})
			} else {
				a.readLargePage(tab, largeRequest{line: max(1, pg.at.line-largePageLines)})
			}
		})
		kit.Btn(c, "下一页", kit.BtnOpt{Small: true, Disabled: pg.next.off >= pg.size}).OnClick(func() {
			a.readLargePage(tab, largeRequest{at: pg.next})
		})
	})
	a.viewerBar(c, func() {
		find := func() {
			if v.query == "" {
				return
			}
			at := pg.at
			if pg.match.off >= 0 && pg.query == v.query && pg.editor != nil {
				at = largePos{off: pg.match.off + int64(len(v.query)), line: pg.match.line}
			}
			a.readLargePage(tab, largeRequest{at: at, query: v.query})
		}
		ui.TextInputBase(c.Key("large-find"), &v.query).Placeholder("在文件中查找").Grow(1).MinWidth(64).OnSubmit(find)
		kit.Btn(c, "查找下一处", kit.BtnOpt{Small: true, Disabled: v.query == ""}).OnClick(find)
	}, func() {
		ui.TextInputBase(c.Key("large-line"), &v.jump).Width(72).Placeholder("跳到行").OnSubmit(func() {
			line, err := strconv.Atoi(strings.TrimSpace(v.jump))
			if err != nil || line < 1 {
				v.err = "请输入有效的行号"
				return
			}
			a.readLargePage(tab, largeRequest{line: line})
		})
	})
	if v.task != nil || v.err != "" {
		a.viewerBar(c, func() {
			notice := v.err
			if v.task != nil {
				notice = "正在读取…"
			}
			ui.Text(c, notice).TextColor(t.Tx3).FontSize(theme.FsCap).SingleLine().MinWidth(0)
		}, func() {
			if v.task != nil {
				kit.Btn(c, "停止", kit.BtnOpt{Small: true}).OnClick(tab.cancelLargeRead)
			} else {
				kit.Btn(c, "重试", kit.BtnOpt{Small: true}).OnClick(func() { a.readLargePage(tab, v.last) })
			}
		})
	}
	if pg.editor != nil {
		pg.editor.Theme, pg.editor.Font = a.editorTheme(), codeUIFont(12)
		editor.View(c.Key("large-"+tab.id), pg.editor).Grow(1).MinHeight(0)
	}
}

func (a *App) demoLargeText(mode string) {
	const p = "large-demo.log"
	if !a.runDemo || diskBacked(a.ide.fs, p) {
		return
	}
	const block = "[10:33:20] 启动工作区\r\n[10:33:21] 开始读取日志\r[10:33:22] 读取完成\n"
	if mode == "entry" {
		_ = a.ide.fs.Write(p, strings.Repeat(block, (9<<20)/len(block)))
		a.openPickedFile(p, true)
		return
	}
	_ = a.ide.fs.Write(p, strings.Repeat(block, 1000))
	tab := &ideTab{id: p, path: p, viewer: "large"}
	a.ide.addTab(tab)
	switch mode {
	case "loading":
		tab.large = &largeText{task: &largeRead{cancel: func() {}}}
	case "error":
		tab.large = &largeText{err: "无法读取这一页，请重试。"}
	default:
		a.openLargeText(tab)
	}
}
