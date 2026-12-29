package app

import (
	"strconv"
	"strings"
)

// parsePathLine 从命令面板查询解析「路径:行[:列]」。相对路径无盘符,只认最后一个「:数字」后缀。
func parsePathLine(q string) (p string, line, col int, ok bool) {
	q = strings.TrimSpace(q)
	if q == "" {
		return "", 0, 0, false
	}
	if strings.HasPrefix(q, ":") {
		rest := strings.TrimSpace(q[1:])
		if n, c, ok2 := parseLineCol(rest); ok2 {
			return "", n, c, true
		}
		return "", 0, 0, false
	}
	for i := len(q) - 1; i >= 0; i-- {
		if q[i] != ':' {
			continue
		}
		tail := strings.TrimSpace(q[i+1:])
		head := strings.TrimSpace(q[:i])
		line, col, ok2 := parseLineCol(tail)
		if !ok2 || head == "" {
			continue
		}
		// 「file.rs:行:列」:末尾单独数字时,再试「路径 + 行:列」两段解析
		if col == 0 && !strings.Contains(tail, ":") {
			if j := strings.LastIndex(head, ":"); j >= 0 {
				mid := strings.TrimSpace(head[j+1:]) + ":" + tail
				if n, c, ok3 := parseLineCol(mid); ok3 {
					p = strings.TrimSpace(head[:j])
					if p != "" {
						return p, n, c, true
					}
				}
			}
		}
		return head, line, col, true
	}
	return "", 0, 0, false
}

func parseLineCol(s string) (line, col int, ok bool) {
	if s == "" {
		return 0, 0, false
	}
	parts := strings.SplitN(s, ":", 2)
	n, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || n < 1 {
		return 0, 0, false
	}
	line = n - 1
	col = 0
	if len(parts) == 2 && strings.TrimSpace(parts[1]) != "" {
		c, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || c < 1 {
			return 0, 0, false
		}
		col = c - 1
	}
	return line, col, true
}

// openFileAtLine 打开文件并跳到行(行号 0 起);列与行尾用于选中。
// 命令面板要「打开后进 IDE」的,由调用方自己 SetMode。
func (a *App) openFileAtLine(p string, line, col int) {
	tab := a.openPickedFile(p, true)
	if tab.buf != nil || tab.textLoad != nil || tab.restoring {
		tab.reveal = &[3]int{line, col, col}
		tab.pendingJump = nil
	}
	a.ide.sel = tab.path
}

// gotoLineInCurrent 转到当前标签的某行与列(0 起);超界夹到末行,列夹到行尾。
func (a *App) gotoLineInCurrent(line, col int) {
	tb := a.ide.cur()
	if tb == nil || tb.st == nil || tb.buf == nil || tb.diff || tb.virt != "" {
		a.toast = "先打开一个文件"
		return
	}
	n := tb.buf.LineCount()
	clamped, ok := a.jumpToLineCol(tb, line, col)
	if !ok {
		return
	}
	if clamped {
		a.toast = "共 " + itoa(n) + " 行,已跳到末行"
	}
}

// paletteOpenFile 命令面板选中文件项:支持查询里带 :行号。
func (a *App) paletteOpenFile(p, query string) {
	tab := a.openPickedFile(p, true)
	if _, line, col, ok := parsePathLine(query); ok && (tab.buf != nil || tab.textLoad != nil || tab.restoring) {
		tab.reveal = &[3]int{line, col, col}
		tab.columnRequest = tab.reveal
		tab.pendingJump = nil
	}
	a.screen = ScreenWork
}
