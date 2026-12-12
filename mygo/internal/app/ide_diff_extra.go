package app

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/kit"
	"gode/internal/theme"
)

const pDiffIgnWS = "scm.ignoreWs"

// setupDiffView 配置差异标签的常驻块头、行选与忽略空白。
func (a *App) setupDiffView(tb *ideTab) {
	dv := tb.dv
	if dv == nil {
		return
	}
	// HunkActions=false 时库只走 Annotations,不会调 RenderHunkActions(diffside.go);注解条里复用 hunkBar。
	dv.HunkActions = false
	a.syncDiffAnns(tb)
	dv.RenderHunkActions = func(c *ui.Context, bar ui.Element, act *editor.DiffHunkActions) {
		a.hunkBar(c, bar, act, tb)
	}
	dv.RenderAnnotation = func(c *ui.Context, an editor.DiffAnnotation) {
		key, _ := an.Key.(string)
		idx := atoi(strings.TrimPrefix(key, "h"))
		a.hunkAnnBar(c, tb, idx)
	}
	if tb.dk == dkWork && tb.dv.Editable {
		dv.LineSelection = true
		dv.OnLineSelection = func(r editor.DiffLineRange) { a.diffLineSel(tb, r) }
	}
}

func (a *App) syncDiffAnns(tb *ideTab) {
	dv := tb.dv
	if dv.Comparing() {
		tb.diffAnnReady, tb.diffHunks, dv.Annotations = false, nil, nil
		return
	}
	ver := [2]uint64{dv.Old.Version(), dv.New.Version()}
	if tb.diffAnnReady && tb.diffAnnVersion == ver {
		return
	}
	tb.diffAnnReady, tb.diffAnnVersion = true, ver
	tb.diffHunks = dv.Hunks()
	anns := make([]editor.DiffAnnotation, 0, len(tb.diffHunks))
	for i, h := range tb.diffHunks {
		line := h.NewStart
		if line < 0 {
			line = h.OldStart
		}
		if line < 0 {
			line = 0
		}
		anns = append(anns, editor.DiffAnnotation{Side: editor.DiffNew, Line: line, Height: 26, Key: "h" + itoa(i)})
	}
	dv.Annotations = anns
}

func (a *App) hunkAnnBar(c *ui.Context, tb *ideTab, i int) {
	if i < 0 || i >= len(tb.diffHunks) {
		return
	}
	tk := a.tk
	bar := ui.Row(c).Height(theme.Px(24)).PaddingX(4).Gap(4).AlignItems(ui.Center).Background(tk.Raised).Border(1, tk.Bd2).Radius(tk.RSm())
	act := &editor.DiffHunkActions{Index: i, Hunk: tb.diffHunks[i]}
	// 按钮必须在 bar 的 Children 里创建,否则成了注解容器的兄弟节点:纵向堆叠并盖住代码行。
	bar.Children(func() { a.hunkBar(c, bar, act, tb) })
}

// diffLineSel 在行号选区上显示行级暂存/还原。
func (a *App) diffLineSel(tb *ideTab, r editor.DiffLineRange) {
	a.ide.diffSelTab, a.ide.diffSelRange = tb, r
}

// diffLineBar 在差异标签顶栏下方画行级操作条。
func (a *App) diffLineBar(c *ui.Context, tb *ideTab) {
	if a.ide.diffSelTab != tb || !tb.dv.Editable {
		return
	}
	r := a.ide.diffSelRange
	if r.Start < 0 {
		return
	}
	t := a.tk
	ui.Row(c).Height(theme.Px(26)).PaddingX(12).Gap(6).AlignItems(ui.Center).Background(t.AcSoft).Children(func() {
		ui.Text(c, "已选第 "+itoa(r.Start+1)+"–"+itoa(r.End+1)+" 行").FontSize(theme.FsCap).TextColor(t.AcTx).Grow(1)
		if tb.dk == dkWork {
			kit.Btn(c, "暂存选中行", kit.BtnOpt{Small: true, Icon: "plus", Disabled: tb.diffBusy}).OnClick(func() { a.stageLineRange(tb, r) })
		}
		if tb.dk != dkStaged {
			kit.Btn(c, "还原选中行", kit.BtnOpt{Variant: kit.BtnGhost, Small: true, Icon: "rewind", Disabled: tb.diffBusy}).OnClick(func() { a.revertLineRange(tb, r) })
		}
		kit.Btn(c, "清除选择", kit.BtnOpt{Variant: kit.BtnGhost, Small: true}).OnClick(func() { a.ide.diffSelTab = nil })
	})
}

func (a *App) stageLineRange(tb *ideTab, r editor.DiffLineRange) {
	a.changeDiff(tb, "暂存", "所选行", true, selectedDiffHunks(tb.dv.Hunks(), r))
}

func (a *App) revertLineRange(tb *ideTab, r editor.DiffLineRange) {
	a.changeDiff(tb, "还原", "所选行", false, selectedDiffHunks(tb.dv.Hunks(), r))
}

func lineNormWS(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	sp := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !sp {
				b.WriteByte(' ')
				sp = true
			}
			continue
		}
		sp = false
		b.WriteRune(r)
	}
	return b.String()
}

// alignWSForDiff 用参照文本替换只差空白的行。
func alignWSForDiff(reference, text string) string {
	referenceLines := strings.Split(reference, "\n")
	lines := strings.Split(text, "\n")
	for i := range lines {
		if i < len(referenceLines) && lines[i] != referenceLines[i] && lineNormWS(lines[i]) == lineNormWS(referenceLines[i]) {
			lines[i] = referenceLines[i]
		}
	}
	return strings.Join(lines, "\n")
}

func (a *App) diffIgnoreWS() bool { return a.prefs.Bool(pDiffIgnWS, false) }

func (a *App) toggleDiffIgnoreWS(tb *ideTab) {
	if tb.dv.New.Modified() {
		tb.diffIssue = "请先保存这个文件的修改，再切换空白差异显示。"
		return
	}
	on := !a.diffIgnoreWS()
	a.prefs.Set(pDiffIgnWS, on)
	a.rebuildDiff(tb)
	log.Info("切换忽略空白差异", "on", on)
}

func (a *App) rebuildDiff(tb *ideTab) {
	if tb == nil || tb.dv == nil {
		return
	}
	a.applyDiffSource(tb, tb.dvOld, tb.dvNew, tb.diffWorkMissing)
}
