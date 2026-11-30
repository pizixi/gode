package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"gode/internal/diag"
)

var eolLog = diag.L("ide-eol")

// 行尾序列(设计稿 ide-nav 三区清单「状态栏 · 编码 / 行尾」)。
// 编辑器缓冲区一律把 \r\n 和孤立的 \r 归一成 \n(mygo v0.10 起,v0.9 只处理 \r\n);
// 文件原来是 CRLF / CR 的,保存时要还原,否则「打开 → 保存」会悄悄把整个文件改成 LF
// (Git 里表现为每一行都变了)。
const (
	eolLF   = "\n"
	eolCRLF = "\r\n"
	eolCR   = "\r" // 经典 Mac 行尾,很少见
)

// detectEOL 取文件里占多数的行尾(CRLF 与 LF 数量相同时算 CRLF,与之前一致);没有换行 = LF。
func detectEOL(src string) string {
	crlf := strings.Count(src, "\r\n")
	lf := strings.Count(src, "\n") - crlf // 单独的 \n
	cr := strings.Count(src, "\r") - crlf // 单独的 \r
	switch {
	case crlf > 0 && crlf >= lf && crlf >= cr:
		return eolCRLF
	case cr > lf && cr > crlf:
		return eolCR
	}
	return eolLF
}

// normEOL 与缓冲区一致:\r\n 与孤立的 \r 都变成 \n。
func normEOL(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// withEOL 把已归一的文本写成目标行尾。
func withEOL(s, eol string) string {
	if eol != eolCRLF && eol != eolCR {
		return s
	}
	return strings.ReplaceAll(s, "\n", eol)
}

func eolLabel(eol string) string {
	switch eol {
	case eolCRLF:
		return "CRLF"
	case eolCR:
		return "CR"
	}
	return "LF"
}

// eolMenu 是状态栏「LF / CRLF」点开的菜单:只改这个标签保存时用的行尾(文件内容里没有 \r,
// 所以切换后标签会显示为「未保存」,⌘S 之后才真正落盘)。
func (a *App) eolMenu(m *ui.Menu) {
	tb := a.ide.cur()
	if tb == nil || tb.buf == nil {
		return
	}
	ro := tb.st != nil && tb.st.ReadOnly
	menuItem(m, tb.eolSource()).Disabled(true)
	if tb.rules.final != 0 {
		label := "项目规则要求保留文件末尾换行"
		if tb.rules.final < 0 {
			label = "项目规则要求移除文件末尾换行"
		}
		menuItem(m, label).Disabled(true)
	}
	if tb.rules.eol != "" && menuItem(m, "遵循项目行尾").Radio(!tb.eolManual).Disabled(ro).Chosen() {
		tb.eolManual, tb.eol = false, tb.eolSaved()
	}
	if menuItem(m, "重新读取项目规则").Chosen() {
		a.refreshProjectRules()
	}
	for _, o := range []struct{ label, eol string }{{"LF(\\n,macOS / Linux)", eolLF}, {"CRLF(\\r\\n,Windows)", eolCRLF}, {"CR(\\r,经典 Mac)", eolCR}} {
		it := menuItem(m, o.label).Radio(tb.targetEOL() == o.eol)
		if ro {
			it.Disabled(true).Tooltip("只读文件不能改行尾")
		}
		if it.Chosen() {
			tb.eol, tb.eolManual = o.eol, true
			eolLog.Info("切换行尾", "path", tb.path, "eol", eolLabel(o.eol))
			a.toast = "行尾:" + eolLabel(o.eol) + "(保存后生效)"
		}
	}
}

func (a *App) encMenu(m *ui.Menu) {
	if tab := a.ide.cur(); tab != nil {
		a.encodingMenuFor(m, tab)
	}
}
