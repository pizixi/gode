package app

import (
	"path/filepath"
	"strings"

	"gode/internal/demo"
	"gode/internal/kit"
)

const (
	termTabMinW       float32 = 72
	termTabMaxW       float32 = 168
	termListMinW      float32 = 120
	termListMaxW      float32 = 280
	termListDefW      float32 = 168
	termAutoMinW      float32 = 640
	termForceHorizW   float32 = 560
	termTitleFontSize float32 = 11.5
	termTabPadX       float32 = 7 + 12 + 4 // chip 左内边距 + 图标 + 间隙
)

const (
	pTermTabs   = "term.tabs"
	pTermListW  = "term.listWidth"
	termTabHorz = 0
	termTabVert = 1
	termTabAuto = 2
)

func (a *App) termTabRawTitle(index int) string {
	if index < 0 || index >= len(a.ide.tps) {
		return ""
	}
	if index == 0 {
		return a.firstTerminalTitle()
	}
	return a.bottomTerminalTitles(index + 1)[index]
}

func (a *App) firstTerminalTitle() string {
	if title := terminalSessionTitle(a.ide.tps[0]); title != "" {
		return title
	}
	return a.termBaseName(0)
}

// bottomTerminalTitles 按顺序生成标题，默认名看前面的最终标题，去重则看归一化的原始标题。
func (a *App) bottomTerminalTitles(limit int) []string {
	count := min(limit, len(a.ide.tps))
	if count <= 0 {
		return nil
	}
	if count == 1 {
		return []string{a.firstTerminalTitle()}
	}
	seenTitles := make(map[string]bool, count)
	seenRaw := make(map[string]bool, count)
	titles := make([]string, count)
	for index, panel := range a.ide.tps[:count] {
		raw := terminalSessionTitle(panel)
		if raw == "" {
			raw = a.termBaseName(index)
			if seenTitles[raw] {
				raw += " " + itoa(index+1)
			}
		}
		title := raw
		normalized := termNormalizeTitle(raw)
		if raw != "" && seenRaw[normalized] {
			title += " " + itoa(index+1)
		}
		titles[index], seenTitles[title], seenRaw[normalized] = title, true, true
	}
	return titles
}

func terminalSessionTitle(tp *termPanel) string {
	if s := strings.TrimSpace(tp.label); s != "" {
		return s
	}
	if tp.preview == "grid" {
		return demo.TermGridTitle
	}
	if tp.t != nil {
		if s := strings.TrimSpace(tp.t.Title()); s != "" {
			return s
		}
	}
	return strings.TrimSpace(tp.demoTitle)
}

// termPathLike 是否应按路径做中间截断。
func termPathLike(s string) bool {
	return strings.Contains(s, "/") || strings.HasPrefix(s, "~")
}

// termNormalizeTitle 展示前规范化(超长命令取可执行文件 basename)。
func termNormalizeTitle(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw
	}
	// zsh / bash 默认的 OSC 标题是「user@host:路径」:前缀对区分终端没有用,只留路径
	if at := strings.IndexByte(raw, '@'); at > 0 {
		if c := strings.IndexByte(raw, ':'); c > at && !strings.ContainsAny(raw[:c], " /") {
			if rest := strings.TrimSpace(raw[c+1:]); rest != "" {
				raw = rest
			}
		}
	}
	sp := strings.IndexByte(raw, ' ')
	if sp <= 0 {
		return raw
	}
	head := raw[:sp]
	if strings.Contains(head, "/") && kit.TextW(raw, termTitleFontSize) > termTabMaxW {
		return filepath.Base(head) + raw[sp:]
	}
	return raw
}

// termTabTitle 把全文截到不超过 maxPx 的显示宽度。
func termTabTitle(raw string, maxPx float32) string {
	raw = termNormalizeTitle(raw)
	if maxPx <= 0 {
		return raw
	}
	if kit.TextW(raw, termTitleFontSize) <= maxPx {
		return raw
	}
	if termPathLike(raw) {
		return ellipsizeMiddle(raw, maxPx, termTitleFontSize)
	}
	return ellipsizeTail(raw, maxPx, termTitleFontSize)
}

// ellipsizeTail 尾部省略号。
func ellipsizeTail(s string, maxW, fontSize float32) string {
	const ell = "…"
	if maxW <= kit.TextW(ell, fontSize) {
		return ell
	}
	runes := []rune(s)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if kit.TextW(string(runes[:mid])+ell, fontSize) <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return ell
	}
	return string(runes[:lo]) + ell
}

// ellipsizeMiddle 中间省略,尽量保留首段与末段。
func ellipsizeMiddle(s string, maxW, fontSize float32) string {
	const ell = "…"
	if maxW <= kit.TextW(ell, fontSize) {
		return ell
	}
	parts := strings.Split(s, "/")
	if len(parts) >= 2 {
		head := parts[0]
		tail := parts[len(parts)-1]
		candidate := head + ell + tail
		if kit.TextW(candidate, fontSize) <= maxW {
			return candidate
		}
	}
	runes := []rune(s)
	n := len(runes)
	if n < 4 {
		return ellipsizeTail(s, maxW, fontSize)
	}
	for keep := n / 3; keep >= 1; keep-- {
		candidate := string(runes[:keep]) + ell + string(runes[n-keep:])
		if kit.TextW(candidate, fontSize) <= maxW {
			return candidate
		}
	}
	return ell
}

// termTabWidths 为横向标签条分配宽度:先压到 max,再等比缩,最后落到 min 并依赖滚动。
func termTabWidths(texts []string, avail float32) []float32 {
	if len(texts) == 0 {
		return nil
	}
	out := make([]float32, len(texts))
	var sum float32
	for i, raw := range texts {
		text := termTabTitle(raw, termTabMaxW-termTabPadX)
		w := kit.TextW(text, termTitleFontSize) + termTabPadX + 8
		w = min(max(w, termTabMinW), termTabMaxW)
		out[i], sum = w, sum+w
	}
	if avail <= 0 || sum <= avail {
		return out
	}
	scale := avail / sum
	for i := range out {
		out[i] = max(termTabMinW, out[i]*scale)
		sum = 0
		for _, w := range out {
			sum += w
		}
		if sum <= avail {
			return out
		}
	}
	for i := range out {
		out[i] = termTabMinW
	}
	return out
}

// termTabsVertical 是否用竖向终端列表。
func (a *App) termTabsVertical(panelW float32) bool {
	if len(a.ide.tps) < 1 {
		return false
	}
	if panelW > 0 && panelW < termForceHorizW {
		return false
	}
	switch a.prefs.Int(pTermTabs, termTabAuto) {
	case termTabHorz:
		return false
	case termTabVert:
		// 用户明确选了「竖向」:只有一个终端时也立刻竖排,否则选了没有任何变化,像是没生效
		return true
	default:
		// 自动:至少 2 个终端、面板够宽才竖排
		return len(a.ide.tps) >= 2 && panelW >= termAutoMinW
	}
}

// termListWidth 竖向列表当前宽度。
func (a *App) termListWidth() float32 {
	if a.ly.termList > 0 {
		return a.ly.termList
	}
	return termListDefW
}
