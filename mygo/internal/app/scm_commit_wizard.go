package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

// commitWizard 是「逐个提交」向导的状态。
type commitWizard struct {
	order    []int          // 要处理的仓库序号(有改动的仓库)
	pos      int            // 当前第几个
	res      map[int]string // 仓库 → ok 已提交 / skip 已跳过
	finished time.Time      // 全部处理完的时刻(之后 6 秒淡出)
	filled   map[int]bool   // 已经预填过说明的仓库(状态读完才预填一次,用户清空后不再覆盖)
}

func (a *App) changedRepoIndices() []int {
	var order []int
	for index, entry := range a.repos {
		if _, _, _, changes := a.repoSummary(index); entry.repo != nil && changes > 0 {
			order = append(order, index)
		}
	}
	return order
}

func (a *App) startCommitWizard() {
	order := a.changedRepoIndices()
	if len(order) == 0 {
		a.toast = "这些仓库都没有未提交的改动"
		return
	}
	a.cw = &commitWizard{order: order, res: map[int]string{}, filled: map[int]bool{}}
	log.Info("开始逐个提交", "repos", len(order))
	a.wizardGo(0)
}

// wizardGo 切到第 pos 个仓库并预填说明。
func (a *App) wizardGo(pos int) {
	w := a.cw
	if w == nil || pos < 0 || pos >= len(w.order) {
		return
	}
	w.pos = pos
	index := w.order[pos]
	if index >= len(a.repos) {
		a.cw = nil
		return
	}
	if a.repoAct != index {
		a.setActiveRepo(index)
	}
	a.sc.commitErr = ""
	a.OpenSCM()
}

// wizardNext 记录当前仓库的结果并前进;最后一个处理完则结束。
func (a *App) wizardNext(res string) {
	w := a.cw
	if w == nil || !w.finished.IsZero() {
		return
	}
	w.res[w.order[w.pos]] = res
	if w.pos+1 < len(w.order) {
		a.wizardGo(w.pos + 1)
		return
	}
	w.finished = time.Now()
	log.Info("逐个提交结束", "committed", w.count("ok"), "skipped", w.count("skip"))
}

// wizardAfterCommit 活动仓库提交成功后调用:向导在进行且就是这个仓库,自动前进。
func (a *App) wizardAfterCommit() {
	w := a.cw
	if w != nil && w.finished.IsZero() && a.repoAct == w.order[w.pos] {
		a.wizardNext("ok")
	}
}

func (w *commitWizard) count(res string) int {
	n := 0
	for _, r := range w.res {
		if r == res {
			n++
		}
	}
	return n
}

// wizardBar 画在源代码管理提交框上方的向导条(没有向导时什么都不画)。
func (a *App) wizardBar(c *ui.Context) {
	w := a.cw
	if w == nil {
		return
	}
	t := a.tk
	if !w.finished.IsZero() {
		if time.Since(w.finished) > 6*time.Second {
			a.cw = nil
			return
		}
		a.frameSoon()
		ui.Row(c).Shrink(0).Gap(6).AlignItems(ui.Center).Padding(7, 8).Margin(2, 2, 6, 2).Radius(t.RSm()).Background(t.OkSoft).Children(func() {
			kit.Ic(c, "check", kit.S12).TextColor(t.Ok)
			msg := "已提交 " + itoa(w.count("ok")) + " 个仓库"
			if names := w.skippedNames(a); len(names) > 0 {
				msg += " · 跳过 " + strings.Join(names, "、")
			}
			ui.Text(c, msg).Grow(1).FontWeight(500).SingleLine()
			kit.Btn(c, "查看图谱", kit.BtnOpt{Variant: kit.BtnGhost, Small: true, Icon: "fork"}).OnClick(a.openGraph)
		})
		return
	}
	cur := w.order[w.pos]
	if cur != a.repoAct { // 手动切走了:暂停,不是退出
		ui.Row(c).Shrink(0).Gap(6).AlignItems(ui.Center).Padding(7, 8).Margin(2, 2, 6, 2).Radius(t.RSm()).Background(t.Fill1).Children(func() {
			kit.Ic(c, "info", kit.S12).TextColor(t.Tx3)
			ui.Text(c, "逐个提交已暂停").Grow(1).TextColor(t.Tx3).SingleLine()
			kit.Btn(c, "回到向导", kit.BtnOpt{Variant: kit.BtnGhost, Small: true}).OnClick(func() { a.wizardGo(w.pos) })
			kit.Ib(c, "x", kit.IbOpt{Small: true, Tip: "退出向导"}).OnClick(func() { a.cw = nil })
		})
		return
	}
	if !w.filled[cur] && a.sc.loaded { // 活动仓库的状态读完后补预填(真实模式刚切过去时还没有改动列表)
		w.filled[cur] = true
		if strings.TrimSpace(a.sc.msg) == "" {
			a.sc.msg = draftCommitMsg(a.sc.changes)
		}
	}
	name := a.repos[cur].name
	sub := name + " · " + a.branch
	if a.sc.commitErr == "" {
		if st, _ := a.sc.split(); a.sc.loaded && len(st) == 0 {
			sub += " · 先在「更改」里暂存要提交的文件"
		} else if strings.TrimSpace(a.sc.msg) != "" {
			sub += " · 已预填说明,检查后 ⌘↩ 提交"
		}
	}
	// 窄栏(导航栏)里放得下:第一行 标题 + 进度 + 跳过 + 退出,第二行说明 / 失败行
	ui.Column(c).Shrink(0).Gap(3).Padding(6, 8).Margin(2, 2, 6, 2).Radius(t.RSm()).Background(t.AcSoft).Border(1, t.Ac).Children(func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			kit.Ic(c, "commit", kit.S12).TextColor(t.Ac)
			ui.Text(c, "逐个提交").FontWeight(500).SingleLine().Shrink(0)
			ui.Text(c, itoa(w.pos+1)+" / "+itoa(len(w.order))).TextColor(t.Tx3).FontSize(theme.FsCap).FontFeatures("tnum").Shrink(0)
			ui.Row(c).Gap(3).Shrink(0).Children(func() {
				for i := range w.order {
					dot := t.Bd2
					switch {
					case i < w.pos:
						dot = t.Ok
					case i == w.pos:
						dot = t.Ac
					}
					ui.Box(c).Size(6, 6).Radius(3).Background(dot)
				}
			})
			ui.Spacer(c).Grow(1)
			if a.sc.commitErr == "" {
				kit.Btn(c, "跳过这个仓库", kit.BtnOpt{Variant: kit.BtnGhost, Small: true}).OnClick(func() { a.wizardNext("skip") })
			}
			kit.Ib(c, "x", kit.IbOpt{Small: true, Tip: "退出向导"}).OnClick(func() { a.cw = nil })
		})
		if a.sc.commitErr != "" {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(4, 2).Radius(t.RSm()).Background(t.ErrSoft).Children(func() {
				kit.Ic(c, "alert", kit.S12).TextColor(t.Err)
				ui.Text(c, name+" · "+a.sc.commitErr).Grow(1).FontSize(theme.FsCap).TextColor(t.Err).MaxLines(2)
				kit.Btn(c, "重试", kit.BtnOpt{Variant: kit.BtnGhost, Small: true}).OnClick(func() { a.scmCommit(false) })
				kit.Btn(c, "跳过这个仓库", kit.BtnOpt{Variant: kit.BtnGhost, Small: true}).OnClick(func() {
					a.sc.commitErr = ""
					a.wizardNext("skip")
				})
			})
		} else {
			ui.Text(c, sub).FontSize(theme.FsMicro).TextColor(t.Tx3).MaxLines(2)
		}
	})
}

func (w *commitWizard) skippedNames(a *App) []string {
	var out []string
	for _, ri := range w.order {
		if w.res[ri] == "skip" && ri < len(a.repos) {
			out = append(out, a.repos[ri].name)
		}
	}
	return out
}
