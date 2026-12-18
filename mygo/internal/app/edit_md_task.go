package app

import (
	"regexp"
	"strings"
)

// mdTaskLinePrefix 匹配任务列表所在行的列表前缀，兼容引用、缩进和有序列表。
var mdTaskLinePrefix = regexp.MustCompile("^((?:[ \\t]*>[ \\t]?)*[ \\t]*(?:[-+*]|[0-9]+[.)])[ \\t]+)\\[[ xX]\\]")

func (a *App) mdToggleTask(tab *ideTab, md *mdState, sourceOffset, line int, checked bool) {
	if tab == nil || tab.buf == nil || md == nil || md.readOnly || md.unsafe != "" || md.ver != tab.buf.Version() {
		return
	}
	source := tab.buf.String()
	start, end, ok := mdTaskLineSpan(source, sourceOffset, line)
	if !ok {
		return
	}
	lineText := source[start:end]
	match := mdTaskLinePrefix.FindStringSubmatchIndex(lineText)
	if match == nil {
		return
	}
	mark := match[3]
	if mark+3 > len(lineText) {
		return
	}
	want := byte(' ')
	if checked {
		want = 'x'
	}
	if lineText[mark+1] == want {
		return
	}
	updated := source[:start] + lineText[:mark+1] + string(want) + lineText[mark+2:] + source[end:]
	tab.buf.Set(updated)
	md.loaded = false
	md.reader, md.viewOptions, md.viewBase = nil, nil, nil
	md.edited = true
	uxLog.Info("预览切换 Markdown 任务", "path", tab.path, "line", line, "checked", checked)
	a.frameSoon()
}

func mdTaskLineSpan(source string, offset, line int) (start, end int, ok bool) {
	if line < 1 || offset < 0 || offset > len(source) {
		return 0, 0, false
	}
	start = offset
	for current := 1; current < line; current++ {
		newline := strings.IndexByte(source[start:], '\n')
		if newline < 0 {
			return 0, 0, false
		}
		start += newline + 1
	}
	end = strings.IndexByte(source[start:], '\n')
	if end < 0 {
		end = len(source)
	} else {
		end += start
	}
	return start, end, true
}
