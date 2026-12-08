package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/kit"
	"gode/internal/theme"
)

// 状态栏的一个小项(.sbar .it:18 高、悬停 fill-1)。
func (a *App) sbItem(c *ui.Context, key string, children func()) ui.Element {
	t := a.tk
	b := ui.ButtonBase(c).Key("sb-" + key).Height(18).PaddingX(5).Gap(4).Radius(t.RXs()).AlignItems(ui.Center).Cursor(ui.CursorPointer).Shrink(0).Transition(kit.Fade)
	if b.Hovered() {
		b.Background(t.Fill1).TextColor(t.Tx1)
	}
	return b.Children(children)
}

// sbTier 状态栏随窗口宽度的收缩档位(0 完整 / 1 <1040 / 2 <860 / 3 <640 / 4 <520):
// 1 藏编码 / 行尾 / 缩进与开发版徽标;2 再藏语言、字号提示、语言服务名(只留图标),更新只留图标;
// 3 截断分支名;4 隐藏同步与诊断计数。
// 分支、光标位置、只读、更新提示等需要留意的项始终保留。
func (a *App) sbTier() int {
	w := a.winW
	switch {
	case w <= 0 || w >= 1040:
		return 0
	case w >= 860:
		return 1
	case w >= 640:
		return 2
	case w >= 520:
		return 3
	default:
		return 4
	}
}

// statusbar 显示仓库、诊断、当前文件和更新状态。
func (a *App) statusbar(c *ui.Context) {
	t := a.tk
	tier := a.sbTier()
	h := float32(theme.HStatus)
	if t.Scheme.ID == "b" {
		h = 24
	}
	r := ui.Row(c).Height(h).PaddingX(8).Gap(6).FontSize(theme.Px(11)).TextColor(t.Tx3).Shrink(0).AlignItems(ui.Center)
	if t.Scheme.ID != "b" {
		r.BorderWidth(1, 0, 0, 0).BorderColor(t.Bd2)
	}
	r.Children(func() {
		if a.branch != "" {
			a.sbItem(c, "branch", func() {
				kit.Ic(c, "branch", kit.S12)
				lbl := ui.Text(c, a.repoBranchLabel())
				if tier >= 3 {
					lbl.SingleLine().MaxWidth(96)
				}
			}).OnClick(func() { a.OpenQuick("branch", "") })
		}
		if tier < 4 && a.repo != nil {
			a.sbItem(c, "sync", func() {
				kit.Ic(c, "refresh", kit.S12)
				txt := "↑1" // 仓库状态读到之前沿用设计稿的示例
				if a.proj != "" {
					txt = "↑0"
				}
				if a.sc.loaded {
					txt = "↑" + itoa(a.sc.ahead)
					if a.sc.behind > 0 {
						txt += " ↓" + itoa(a.sc.behind)
					}
				}
				ui.Text(c, txt)
			}).OnClick(func() { a.OpenSCM() })
		}
		if tier < 4 {
			a.sbItem(c, "diag", func() {
				ne, nw := a.lspCounts()
				if a.runDemo && a.proj == "" && ne+nw == 0 {
					nw = 1
				}
				kit.Ic(c, "errc", kit.S12).TextColor(map[bool]ui.Color{true: t.Err, false: t.Tx3}[ne > 0])
				ui.Text(c, itoa(ne))
				kit.Ic(c, "alert", kit.S12).TextColor(map[bool]ui.Color{true: t.Warn, false: t.Tx3}[nw > 0])
				ui.Text(c, itoa(nw))
			}).OnClick(func() { a.ide.bottomOpen, a.ide.bottomTab = true, "problems" })
		}
		ui.Row(c).Key("sb-ide").Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			if tab := a.ide.cur(); tab != nil && !tab.diff && tab.st != nil {
				a.ensureProjectRules(tab)
				p := tab.st.CursorPos()
				// 点光标位置 = 转到行(与 VS Code 一致,键盘 ⌃G 同一入口)
				a.sbItem(c, "pos", func() { ui.Text(c, "行 "+itoa(p.Line+1)+",列 "+itoa(p.Col+1)).FontFeatures("tnum") }).OnClick(a.openGotoLine)
				indent := tab.st.TabSize
				if indent < 1 {
					indent = 4
				}
				if tier >= 1 {
					// 窄了先让出缩进 / 编码 / 行尾(低频,命令面板与右键里仍可改)
				} else if tab.st.Indent == editor.IndentTabs {
					kit.MenuBtn(a.sbItem(c, "indent", func() { ui.Text(c, "Tab") }).Tooltip(a.indentSource(tab)), a.indentMenu)
				} else {
					kit.MenuBtn(a.sbItem(c, "indent", func() { ui.Text(c, "空格:"+itoa(indent)) }).Tooltip(a.indentSource(tab)), a.indentMenu)
				}
				if n := a.prefs.Int(pEdFont, edFontDefault); tier < 2 && a.prefs.Has(pEdFont) && n != edFontDefault {
					// 字号被改过:状态栏常驻提示,点一下恢复默认(⌘0)
					a.sbItem(c, "edfont", func() {
						ui.Text(c, "字号 "+itoa(n)+"px · 恢复")
					}).OnClick(a.resetEditorFont)
				}
				if tier < 2 {
					a.mcStatusChip(c, tab)
				}
				if tab.diskRO {
					a.sbItem(c, "ro", func() { ui.Text(c, "只读") }).Tooltip("点击解除只读,开始编辑").OnClick(func() { a.unlockReadOnly(tab) })
				}
				if tier < 1 {
					if tab.isUntitled() {
						ui.Text(c, tab.encoding.label()).TextColor(t.Tx3).Tooltip("首次保存使用 UTF-8")
					} else {
						kit.MenuBtn(a.sbItem(c, "enc", func() { ui.Text(c, tab.encoding.label()) }).Tooltip("文件编码 · 以其他编码重新打开"), a.encMenu)
					}
					kit.MenuBtn(a.sbItem(c, "eol", func() { ui.Text(c, eolLabel(tab.targetEOL())) }).Tooltip(tab.eolSource()), a.eolMenu)
				}
				if tier < 2 {
					kit.MenuBtn(a.sbItem(c, "lang", func() { ui.Text(c, langLabel(tab)) }).Tooltip("语言模式(点击切换)"), a.langMenu)
				}
				if a.proj != "" {
					a.lspStatus(c, tab, tier >= 2)
				} else if srv := lspName(langLabel(tab)); srv != "" && a.demoExtra && tier < 2 {
					a.sbItem(c, "lsp", func() { kit.Ic(c, "okc", kit.S12).TextColor(t.Ok); ui.Text(c, srv) })
				}
			}
		})
		ui.Spacer(c).Grow(1)
		// 已是最新时不占状态栏;只有检查中 / 有新版本 / 下载 / 失败等需要用户留意的状态才显示
		// (「已是最新」在设置 → 关于里查看)。
		if lbl := a.updLabel(); lbl != "" && a.updSt.Phase != updLatest {
			upd := a.sbItem(c, "upd", func() {
				kit.Ic(c, "download", kit.S12).TextColor(t.Ac)
				if tier < 2 {
					ui.Text(c, lbl).TextColor(t.Ac)
				}
			})
			if tier >= 2 {
				upd.Tooltip(lbl) // 窄了只留图标,文案放悬停提示
			}
			upd.OnClick(func() { a.togglePop("upd") })
			a.updPopup(c, upd)
		}
		if a.devBadge != "" && t.Scheme.ID != "x" && tier < 1 {
			kit.Tag(c, a.devBadge, kit.KAc)
		}
	})
}

// lspName 返回某语言默认使用的语言服务器名(没有则为空)。
func lspName(lang string) string {
	switch lang {
	case "Rust":
		return "rust-analyzer"
	case "Go":
		return "gopls"
	case "Python":
		return "Pyright"
	case "TypeScript", "JavaScript":
		return "typescript-language-server"
	}
	return ""
}

// lspStatus 是状态栏里当前文件的语言服务状态:就绪 / 启动中(带索引进度)/ 没装 / 失败;点击打开问题面板(安装与重试在那里)。
func (a *App) lspStatus(c *ui.Context, tab *ideTab, compact bool) {
	t := a.tk
	s := a.lspFor(tab.path)
	if s == nil {
		return
	}
	it := a.sbItem(c, "lsp", func() {
		switch s.state {
		case lspReady:
			kit.Ic(c, "okc", kit.S12).TextColor(t.Ok)
			if !compact {
				ui.Text(c, s.spec.Name)
				if s.work != "" {
					ui.Text(c, s.work).TextColor(t.Tx4).SingleLine().MaxWidth(160)
				}
			}
		case lspStarting:
			kit.Spin(c, t.Tx3)
			line := s.spec.Name + " 启动中…"
			if w := strings.TrimSpace(s.work); w != "" {
				line = s.spec.Name + " " + w
			}
			if !compact {
				ui.Text(c, line).TextColor(t.Tx3).SingleLine().MaxWidth(200)
			}
		case lspMissing:
			kit.Ic(c, "alert", kit.S12).TextColor(t.Warn)
			if !compact {
				ui.Text(c, "未安装 "+s.spec.Name).TextColor(t.Warn)
			}
		default:
			kit.Ic(c, "errc", kit.S12).TextColor(t.Err)
			if !compact {
				ui.Text(c, s.spec.Name+" 未运行").TextColor(t.Err)
			}
		}
	})
	if compact { // 只留状态图标,文案放悬停提示(错误 / 未安装的图标仍是醒目的黄 / 红)
		tip := s.spec.Name
		switch s.state {
		case lspStarting:
			tip += " 启动中…"
		case lspMissing:
			tip = "未安装 " + s.spec.Name
		case lspReady:
		default:
			tip += " 未运行"
		}
		it.Tooltip(tip)
	}
	it.OnClick(func() { a.ide.bottomOpen, a.ide.bottomTab = true, "problems" })
}
