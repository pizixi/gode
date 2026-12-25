package app

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/product"
	"gode/internal/theme"
)

// 行构造器:让下面的分类定义读起来像设计稿的 R(...)。
func rSeg(key, title, desc string, def int, opts ...string) setRow {
	return setRow{key: key, title: title, desc: desc, kind: kSeg, def: def, opts: opts}
}
func rTog(key, title, desc string, def bool) setRow {
	return setRow{key: key, title: title, desc: desc, kind: kTog, def: def}
}
func rStp(key, title, desc string, def, lo, hi, step int, unit string) setRow {
	return setRow{key: key, title: title, desc: desc, kind: kStep, def: def, min: lo, max: hi, step: step, unit: unit}
}
func rFld(key, title, desc, def string, w float32, mono bool, ph string) setRow {
	return setRow{key: key, title: title, desc: desc, kind: kField, def: def, w: w, mono: mono, ph: ph}
}
func rCustom(title, desc string, right func(a *App, c *ui.Context)) setRow {
	return setRow{title: title, desc: desc, kind: kNone, right: right}
}
func rPreview(id string) setRow { return setRow{kind: kPreview, pvID: id} }
func restart(r setRow) setRow   { r.restart = true; return r }

// rowBox 是自定义块里的一行(与设置行同样的内边距与分隔线)。
func rowBox(a *App, c *ui.Context, first bool, minH float32) ui.Element {
	r := ui.Row(c).MinHeight(minH).Padding(6, 12).Gap(12).AlignItems(ui.Center)
	if !first {
		r.BorderWidth(1, 0, 0, 0).BorderColor(a.tk.Bd1)
	}
	return r
}

// iconBox 是列表行左侧的 26px 图标方块(.si-box)。
func iconBox(a *App, c *ui.Context, icon string) {
	ui.Row(c).Size(26, 26).Radius(a.tk.RSm()).Background(a.tk.Fill1).Justify(ui.Center).AlignItems(ui.Center).Shrink(0).TextColor(a.tk.Tx2).
		Children(func() { kit.Ic(c, icon, kit.S12) })
}

// titled 是两行(标题 + 说明)的左侧文字块。
func titled(a *App, c *ui.Context, title, desc string, mono bool) {
	ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
		ui.Text(c, title).FontWeight(500).SingleLine()
		if desc != "" {
			d := ui.Text(c, desc).FontSize(theme.FsCap).TextColor(a.tk.Tx3).SingleLine()
			if mono {
				d.Font(theme.CodeFont())
			}
		}
	})
}

// keycap 画一个快捷键(用 kit.Kbd 的键帽)。
func keycap(c *ui.Context, combo string) {
	kit.Kbd(c, strings.Fields(combo)...)
}

// ───────── 外观的自定义块 ─────────

// layCards 是三张布局方案卡:点击立即切换整个窗口。
func layCards(a *App, c *ui.Context) {
	t := a.tk
	ui.Column(c).Padding(10, 12, 12, 12).Gap(8).Children(func() {
		ui.Text(c, "三种布局共用同一套样式与组件，差异在于面板分隔与导航位置。点击即可切换。").
			FontSize(theme.FsCap).TextColor(t.Tx3).LineHeight(1.5)
		info := map[string][2]string{
			"a": {"Ink", "同一平面,细线分隔"},
			"b": {"Float", "面板浮在底色上,圆润柔和"},
			"c": {"Rail", "图标轨常驻,步骤串成时间轴"},
		}
		ui.Row(c).Gap(8).Children(func() {
			for _, s := range theme.Schemes {
				on := t.Scheme.ID == s.ID
				card := ui.ButtonBase(c).Key("lay-"+s.ID).Grow(1).Basis(0).MinWidth(0).Padding(5, 5, 7, 5).Gap(4).Radius(t.RMd()).Cursor(ui.CursorPointer).
					Column().AlignItems(ui.Stretch).Transition(kit.Fade)
				switch {
				case on:
					card.Background(t.AcSoft).Border(1.5, t.Ac)
				case card.Hovered():
					card.Background(t.Fill1).Border(1, t.Bd3)
				default:
					card.Border(1, t.Bd2)
				}
				card.OnClick(func() { a.prefs.Set(kScheme, s.ID); a.applyPrefs() })
				card.Children(func() {
					layPreview(a, c, s.ID)
					ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, s.Name).FontWeight(500)
						ui.Text(c, info[s.ID][0]).FontSize(theme.FsMicro).TextColor(t.Tx4)
					})
					ui.Text(c, info[s.ID][1]).FontSize(theme.FsCap).TextColor(t.Tx3).LineHeight(1.4)
				})
			}
		})
	})
}

// layPreview 是方案卡里的微缩示意图:侧栏 / 主区(三条横线)/ 工作区。
func layPreview(a *App, c *ui.Context, id string) { layPreviewSized(a, c, id, 0, 70) }

// layPreviewSized 同 layPreview,可指定宽(0 = 随父级撑满)与高;标题栏「布局」浮窗里用小一号的。
func layPreviewSized(a *App, c *ui.Context, id string, w, h float32) {
	t := a.tk
	box := ui.Row(c).Height(h).Padding(4)
	if w > 0 {
		box.Width(w).Shrink(0)
	}
	box = box.Padding(4).Gap(1).Radius(t.RSm()).Background(t.Chrome).Border(1, t.Bd1).Clip().AlignItems(ui.Stretch)
	if id == "b" {
		box.Gap(3)
	}
	box.Children(func() {
		panel := func(grow float32, plain bool, edge string) ui.Element {
			p := ui.Column(c).Grow(grow).Basis(0).Radius(1)
			switch {
			case plain && edge == "r":
				p.BorderWidth(0, 1, 0, 0).BorderColor(t.Bd2)
			case plain && edge == "l":
				p.BorderWidth(0, 0, 0, 1).BorderColor(t.Bd2)
			case plain:
			default:
				p.Background(t.BG)
				if id == "b" {
					p.Radius(5)
					for _, s := range t.Shadow1() {
						p.Shadow(s.X, s.Y, s.Blur, s.Spread, s.Color)
					}
				}
			}
			return p
		}
		if id == "c" {
			ui.Box(c).Width(8).Margin(0, 2, 0, 0).BorderWidth(0, 1, 0, 0).BorderColor(t.Bd2)
		}
		sd := 24
		if id == "c" {
			sd = 20
		}
		panel(float32(sd), id == "a" || id == "b", "r")
		panel(54, false, "").Padding(5).Gap(3).Children(func() {
			ui.Box(c).Height(3).Radius(2).Background(t.Ac).WidthPercent(60)
			ui.Box(c).Height(3).Radius(2).Background(t.Fill3)
			ui.Box(c).Height(3).Radius(2).Background(t.Fill3).WidthPercent(75)
		})
		panel(22, id == "a", "l")
	})
}

// themeCards 是六张主题卡(预览:侧栏 + 主区三条线)。
func themeCards(a *App, c *ui.Context) {
	t := a.tk
	ui.Row(c).Gap(6).Wrap().Children(func() {
		for _, p := range theme.Palettes {
			on := a.pal.ID == p.ID
			tk := theme.Resolve(a.tintedPal(p), t.Scheme, "")
			card := ui.ButtonBase(c).Key("th-" + p.ID).Width(92).Padding(4).Radius(t.RMd()).Cursor(ui.CursorPointer).Column().AlignItems(ui.Stretch).Transition(kit.Fade)
			switch {
			case on:
				card.Border(1.5, t.Ac)
			case card.Hovered():
				card.Border(1, t.Bd3)
			default:
				card.Border(1, ui.Transparent)
			}
			card.OnClick(func() { a.prefs.Set(kTheme, p.ID); a.applyPrefs() })
			card.Children(func() {
				ui.Row(c).Height(50).Radius(t.RMd()-2).Background(tk.Chrome).Border(1, tk.Bd1).Clip().Children(func() {
					ui.Box(c).WidthPercent(28)
					ui.Column(c).Grow(1).Background(tk.BG).Padding(7, 6).Gap(4).Children(func() {
						ui.Box(c).Height(4).Radius(2).Background(tk.Ac).WidthPercent(60)
						ui.Box(c).Height(4).Radius(2).Background(tk.Tx1.Alpha(.22)).WidthPercent(90)
						ui.Box(c).Height(4).Radius(2).Background(tk.Tx1.Alpha(.22)).WidthPercent(70)
					})
				})
				ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Padding(5, 3, 1, 3).Children(func() {
					ui.Text(c, p.Name).FontWeight(500)
					d := "浅"
					if p.Dark {
						d = "深"
					}
					ui.Text(c, d).FontSize(theme.FsMicro).TextColor(t.Tx4)
				})
			})
		}
	})
}

// accentSwatches 是 8 个强调色圆点(第一个是「沿用主题」)。
func accentSwatches(a *App, c *ui.Context) {
	t := a.tk
	cur := a.prefs.Int(kAccent, 0)
	ui.Row(c).Gap(8).Shrink(0).Children(func() {
		for i := 0; i < 8; i++ {
			col := accentOf(a.pal, i)
			if col == "" {
				col = a.pal.Accent
				if s := theme.TintAccent(a.prefs.Int(kTint, 0), a.pal.Dark); s != "" {
					col = s // 套了预设色调:「沿用主题」这一格显示该色调的推荐强调色
				}
			}
			b := ui.ButtonBase(c).Key("sw-"+itoa(i)).Size(16, 16).Radius(8).Background(ui.Hex(col)).Cursor(ui.CursorPointer).Shrink(0).
				Transition(ui.ElementTransition{Size: true, Duration: kit.DurBase, Ease: kit.EaseSpring})
			if i == cur {
				b.Shadow(0, 0, 0, 2, t.Raised).Shadow(0, 0, 0, 3.5, t.Tx1)
			}
			if b.Clicked() {
				if i == 0 {
					a.prefs.Reset(kAccent)
				} else {
					a.prefs.Set(kAccent, i)
				}
				a.applyPrefs()
			}
		}
	})
}

func spark(a *App, c *ui.Context, vals []float64) {
	t := a.tk
	box := ui.Box(c).Size(120, 26).Shrink(0)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if len(vals) < 2 {
			return
		}
		lo, hi := vals[0], vals[0]
		for _, v := range vals {
			lo, hi = min(lo, v), max(hi, v)
		}
		if hi == lo {
			hi = lo + 1
		}
		pts := make([][2]float32, len(vals))
		for i, v := range vals {
			pts[i] = [2]float32{r.X + float32(i)/float32(len(vals)-1)*r.W, r.Y + r.H - 2 - float32((v-lo)/(hi-lo))*(r.H-4)}
		}
		p.StrokePolyline(pts, 1.5, t.Ac)
	})
}

func launchAndWindowRows() []setRow {
	rows := []setRow{rTog(pRestore, "恢复上次的项目与布局", "启动时打开上次的项目；在本机记住布局、未命名标签和未保存草稿。", true)}
	if runtime.GOOS == "darwin" {
		rows = append(rows, rSeg(pCloseWin, "关闭窗口时", "隐藏时可从 Dock 恢复，保留当前编辑状态", 0, "隐藏", "退出"))
	}
	return rows
}

// settingsTabs 的导航顺序由 setNavGroups 决定。
var settingsTabs = []setTabDef{
	{id: "general", title: "通用", icon: "sliders", desc: "启动、窗口、输入与界面语言。", groups: []setGroup{
		{title: "启动与窗口", rows: launchAndWindowRows()},
		{title: "语言", rows: []setRow{
			rCustom("界面语言", "目前仅提供简体中文", func(a *App, c *ui.Context) { kit.Chip(c, "简体中文", kit.ChipOpt{Line: true}) }),
		}},
	}, note: "可用 ⇧⌘N 新开编辑窗口。"},

	{id: "appearance", title: "外观", icon: "palette", desc: "壁纸、窗口、主题、布局与表面色调。", groups: []setGroup{
		windowAppearanceGroup(),
		{title: "界面布局", body: func(a *App, c *ui.Context) { layCards(a, c) }},
		{title: "主题", body: func(a *App, c *ui.Context) {
			ui.Column(c).Padding(10, 12).Children(func() { themeCards(a, c) })
			a.settingsRow(c, rTog(pSysFollow, "跟随系统深浅色", "使用所选主题的浅色或深色配对", false), false)
		}},
		{title: "强调色", rows: []setRow{
			{key: kAccent, title: "强调色", desc: "按钮、选中态、焦点环、选区、链接等使用的主题色;每个主题单独记忆,并按明暗自动调整明度", kind: kNone, def: 0,
				right: func(a *App, c *ui.Context) { accentSwatches(a, c) }},
		}},
		{title: "背景与表面", rows: bgSurfaceRows()},
		{title: "密度与形状", rows: []setRow{
			{key: kDensity, title: "界面密度", desc: "行高:紧凑 −2 / 标准 / 宽松 +2(在当前布局的基础上)", kind: kSeg, def: 1, opts: []string{"紧凑", "标准", "宽松"}},
			{key: kRadius, title: "圆角", desc: "圆角大小:利落 ×0.55 / 适中 / 圆润 ×1.35", kind: kSeg, def: 1, opts: []string{"利落", "适中", "圆润"}},
		}},
	}},

	{id: "typography", title: "字体与尺寸", icon: "align", desc: "界面缩放、Markdown 正文字号与设置页宽度。", groups: []setGroup{
		{title: "界面与正文", rows: []setRow{
			rPreview("typo"),
			rSeg(pFontPreset, "字号预设", "同时调整界面大小与预览字号;手动改动后自动显示「自定义」", 1, "紧凑", "标准", "舒适", "大字", "自定义"),
			rStp(pUIScale, "界面大小", "侧栏、列表、菜单、按钮、文件树等所有界面文字、图标与行高整体缩放(90%–150%,默认 100%)", theme.DefaultUIScale, theme.MinUIScale, theme.MaxUIScale, 5, "%"),
			rStp(pFontScale, "Markdown 正文字号", "用于所见即所得模式，不影响源码和终端", 100, 85, 150, 5, "%"),
		}},
		{title: "内容宽度", rows: []setRow{
			rSeg(pSetWidth, "设置页内容宽度", "设置主栏内容列;窗口较窄时自动铺满", 1, "窄", "标准", "宽", "特宽", "占满"),
			rPreview("width"),
		}},
		{title: "文件树", rows: []setRow{
			rTog("appearance.fileIcons", "彩色文件图标", "按文件类型给图标上色;关闭后全部用灰色。作用于文件树、标签、搜索与源代码管理", true),
		}},
	}},

	{id: "motion", title: "动效与反馈", icon: "spark", desc: "动画、列表切换与滚动条。", groups: []setGroup{
		{title: "演示", rows: []setRow{{
			title: "动效总览",
			desc:  "只读清单与预览重放;命令面板也可搜「动效总览」",
			kind:  kNone,
			right: func(a *App, c *ui.Context) {
				kit.Btn(c, "打开…", kit.BtnOpt{Small: true, Icon: "spark"}).OnClick(a.openMotionCatalog)
			},
		}}},
		{title: "动效", rows: []setRow{
			rTog("appearance.motion", "动效", "控制面板、菜单及列表过渡；也跟随系统「减弱动态效果」", true),
			rSeg("appearance.navDrop", "列表落下速度", "切换侧栏或项目时,列表行逐一出现", 1, "慢", "标准", "快", "无"),
			rSeg(pScrollbar, "滚动条", "自动隐藏:滚动时出现,停止约 3 秒后隐藏;跟随系统:MyGo 默认;始终显示", 1, "跟随系统", "自动隐藏", "始终显示"),
		}},
	}},

	brandSettingsTab(),

	{id: "shortcuts", title: "快捷键", icon: "kbd", desc: "点击键帽录制。输入修饰键加按键，或使用功能键；系统保留键和作用域冲突会提示。", groups: shortcutGroupsLive()},

	{id: "editor", title: "编辑器", icon: "code", desc: "代码编辑器的字体、显示、格式化与 Git 追溯。", groups: []setGroup{
		{title: "文件树", rows: []setRow{
			rTog(pTreePreview, "单击打开预览标签", "开启时单击预览、双击保留；关闭时单击直接保留。修改预览文件时会自动保留标签。", true),
			rTog("explorer.autoReveal", "自动定位当前文件", "切换编辑器标签时,在左侧文件树展开各级目录并选中该文件(只随标签变化触发一次)", true),
			rTog("explorer.autoRevealWhenVisible", "仅在文件树可见时自动定位", "左侧导航停在「源代码管理」等其它分段时,先不切树;回到「文件」后再定位", false),
			rTog("explorer.autoRevealScroll", "定位后滚动到可见", "选中后若该行不在文件树视口内则自动滚动(已可见则不滚)", true),
		}},
		{title: "字体", rows: []setRow{
			{key: pEdFamily, title: "代码字体", desc: "常见等宽、系统字体与逗号分隔回退链", kind: kNone},
		}, body: func(a *App, c *ui.Context) { a.codeFontPickerBody(c) }},
		{title: "字号与缩进", rows: []setRow{
			rStp("editor.fontSize", "字号", "代码文字大小,默认 13(⌘+ / ⌘- / ⌘0 随时调)", 13, 9, 24, 1, "px"),
			rTog(pEdLig, "字体连字", "=> != -> 画成一个字形;仅对支持连字的字体生效(JetBrains Mono / Fira Code);终端另有自己的开关", true),
			{key: pEdIndent, title: "缩进", desc: "自动检测文件缩进，无法判断时跟随语言；项目 .editorconfig 优先。", kind: kNone, def: indentFollow, right: (*App).indentPicker},
			rSeg("editor.autosave", "自动保存", "", 1, "关", "延时", "失焦"),
		}},
		{title: "迷你地图", rows: []setRow{
			rTog("editor.minimap", "显示迷你地图", "", true),
			rSeg("editor.minimapSlider", "滑块", "视口滑块何时显示", 0, "悬停", "常驻"),
			rSeg("editor.minimapWidth", "宽度", "宽一点能看清更多列", 1, "窄", "中", "宽"),
			rTog("editor.minimapGit", "Git 改动刻度", "", true),
		}},
		{title: "显示", rows: []setRow{
			rTog("editor.lineNumbers", "行号", "", true),
			rTog("editor.folding", "代码折叠", "", true),
			rTog("editor.wrap", "自动换行", "", false),
			rTog("editor.bracketMatch", "括号配对高亮", "", true),
			rTog("editor.bracketColor", "括号配对着色", "", true),
			rTog("editor.bracketGuide", "括号配对竖线", "", true),
			rTog("editor.syntax", "语法高亮", "", true),
			rTog("editor.codelens", "CodeLens", "在函数或类型上方显示引用数量与测试入口,默认关闭", false),
			rTog("editor.scopeHighlight", "高亮当前所在范围", "行号槽竖条 + 活动缩进线;范围外不变暗", true),
			rSeg("editor.scopeStyle", "范围样式", "默认仅显示竖条", 0, "仅竖条", "竖条 + 淡底色"),
		}},
		{title: "Markdown 与格式化", rows: []setRow{
			rSeg(pMdView, "Markdown 默认视图", "打开 .md、.markdown 和 .mdc 时使用的视图。可在当前标签单独切换。", mdDefaultView, "所见即所得", "源码"),
			rTog("editor.trimOnSave", "保存时去掉行尾空白", "并保证文件末尾只有一个换行", false),
			rTog(pFmtSave, "保存时格式化", "保存时使用内置格式化。关闭总开关会保留各类型的选择。", false),
			rCustom("文件类型", "可多选。全选或全不选也决定新类型的默认值；之后可单独调整。", (*App).formatBatchControls),
		}, body: (*App).formatTypeControl},
		{title: "Git 追溯", rows: []setRow{
			rTog("editor.blameInline", "行内追溯", "光标行末尾显示作者与时间", true),
			rTog("editor.blameGutter", "追溯栏", "行号左侧逐行显示提交", false),
		}},
		{title: "本地历史", rows: []setRow{rTog(pLocalHistory, "记录本地历史", "保存和批量替换时保留旧文本，每文件最多 20 版，每版最多 2 MiB，共 64 MiB。", true)}},
		{title: "当前项目", body: projectOptionsBody},
	}},

	{id: "lsp", title: "语言服务", icon: "brain", desc: "语言服务器(LSP)与工作区诊断、忽略规则。", groups: []setGroup{
		{title: "语言服务", rows: []setRow{
			rTog("editor.lsp", "启用语言服务", "悬停、补全、转到定义、诊断", true),
			rTog("editor.inlay", "内联提示", "类型与参数名(inlayHint);无能力时自动跳过", true),
			rTog("lsp.workspaceDiag", "工作区级诊断", "工作区分段下可拉取或扫描项目源文件(有上限)", true),
			{key: pWorkspaceDiagLimit, title: "工作区扫描文件上限", desc: "1–5,000 个候选文件，默认 2,000。下次检查生效，不限制服务器返回的全局诊断。回车应用，Esc 取消。", kind: kNone, right: (*App).workspaceLimitControl},
			rTog("lsp.workspaceDiagGitignore", "扫描时包含被 gitignore 的文件", "开启时跳过 Git 忽略规则，仍排除隐藏项及 target、node_modules 等常见产物目录。", false),
		}},
		{title: "语言服务器", body: func(a *App, c *ui.Context) { a.lspBody(a, c) }},
		{title: "Go 调试", rows: []setRow{rFld(pDelvePath, "Delve 路径", "留空时使用 PATH 中的 dlv。请选择支持当前 Go 版本的调试器。", "", 200, true, "dlv")}},
		{title: "忽略规则", body: func(a *App, c *ui.Context) { ignoreArea(a, c) }},
	}},

	{id: "terminal", title: "终端", icon: "terminal", desc: "内置终端的外观与 Shell。", groups: []setGroup{
		{title: "外观", rows: []setRow{
			rStp("term.fontSize", "字号", "终端文字大小,默认 13(与编辑器一致),行高自动按比例换算", 13, 9, 24, 1, "px"),
			rSeg(pTermFontWeight, "字重", "普通文本的默认粗细;ANSI 粗体仍为 700", 0, "常规", "粗体"),
			rSeg("term.lineHeight", "行高", "", 1, "紧凑", "标准", "宽松"),
			rStp(pTermLetterSpacing, "字间距", "暂未接列宽调节(仅占位偏好);盒绘字符仍按等宽格对齐", 0, 0, 0, 1, "px"),
			rSeg("term.cursor", "光标形状", "", 0, "块", "竖线", "下划线"),
			rTog("term.blink", "光标闪烁", "", true),
			rSeg(pTermCursorDim, "非聚焦光标", "终端失焦时的光标透明度", 1, "柔和", "标准", "醒目"),
			rTog("term.copyOnSelect", "选择即复制", "在终端里选中文字(拖选、双击选词、三击选行)松手后自动复制到剪贴板", false),
			{key: pTermScrollback, title: "回看行数", desc: "500–50,000 行，默认 10,000。自动折行不额外计数；仅对新终端生效。回车应用，Esc 取消。", kind: kNone, right: (*App).scrollbackControl},
			rStp(pTermWheel, "滚轮灵敏度", "回看历史时每次滚动的行数(鼠标跟踪模式仍转发给 shell)", 3, 1, 5, 1, "行"),
			rTog(pTermLigatures, "字体连字", "calt / liga;仅对支持连字的字体生效", false),
			rTog("term.nerdFallback", "无 Nerd Font 时回退", "所选 Nerd 字体未安装时改用系统等宽并保留 CJK / Emoji 回退链", true),
			rSeg("term.tabs", "标签排列", "选「竖向」时单终端也竖排;「自动」≥2 个终端且面板 ≥640 才竖排;<560 或窄档强制横向", 2, "横向", "竖向", "自动"),
		}},
		{title: "字体", rows: []setRow{
			{key: pTermFontManual, title: "字体选择器", desc: "常见等宽、系统字体与逗号分隔回退链", kind: kNone},
		}, body: func(a *App, c *ui.Context) { a.termFontPickerBody(c) }},
		{title: "交互", rows: []setRow{
			rSeg(pTermRightClick, "右键行为", "有选区时右键复制；无选区时按此设置处理。", 0, "上下文菜单", "直接粘贴"),
			rSeg(pTermLinkMod, "打开链接", "按住修饰键点击终端里的链接", 0, "⌘ 点击", "⌃ 点击"),
			rTog(pTermOptionMeta, "Option 作 Meta", "把 ⌥ 发给 shell 的 Meta 键(Emacs / readline)", false),
			rSeg(pTermBell, "响铃 (BEL)", "0x07 视觉闪屏;系统蜂鸣未接", 1, "关", "视觉", "视觉+记录"),
			rTog(pTermPasteMulti, "粘贴多行前确认", "", true),
			rSeg(pTermCloseConfirm, "关闭终端前确认", "", 0, "有前台命令", "始终", "从不"),
		}},
		{title: "Shell", rows: termShellRows()},
	}, note: "ANSI 调色板跟随全局主题;自定义 16 色与最小对比度尚未接(见设计稿已知缺口)。"},

	{id: "scm", title: "源代码管理", icon: "branch", desc: "改动面板、差异与 Worktree。", groups: []setGroup{
		{title: "改动面板", rows: []setRow{
			rSeg("scm.diff", "Diff 视图", "改动、提交详情里差异的默认呈现;差异块右上角也能随时切换", 0, "左右", "统一"),
			rFld("scm.diffMax", "Diff 大小上限", "超过这个大小的文件不计算 diff,避免卡顿", "512 KB", 100, false, ""),
			rTog("scm.fetch", "自动获取远端", "每 5 分钟 git fetch", false),
			rTog(pScmExpandAll, "多仓库:全部展开", "多根工作区里每个仓库各显示一整块更改与提交框(默认只显示活动仓库 + 总览)", false),
		}},
		{title: "Worktree", rows: []setRow{
			rFld(pScmWorktrees, "存放位置", "新建 worktree 的目录放这里,每个叫「项目名-分支名」", tildePath(worktreeBase("")), 200, true, ""),
		}, body: func(a *App, c *ui.Context) { a.scmWorktreeBody(c) }},
	}},

	{id: "perf", title: "性能与诊断", icon: "activity", desc: "帧率、资源曲线、慢操作、日志与诊断包;数据仅在本机,默认不上报。", groups: perfGroups, note: perfTabNote},

	{id: "advanced", title: "高级", icon: "wrench", desc: "数据、运行模式与重置。", groups: []setGroup{
		{title: "数据", rows: []setRow{
			rCustom("数据目录", "设置、日志与诊断包所在目录", func(a *App, c *ui.Context) {
				dir := diag.Home()
				if abs, err := filepath.Abs(dir); err == nil {
					dir = abs
				}
				kit.Mono(c, dir, a.tk.Tx2).SingleLine().MaxWidth(280).Tooltip(dir)
				kit.Btn(c, "打开", kit.BtnOpt{Small: true, Icon: "folder"}).OnClick(func() { a.openPath(dir) })
			}),
			{key: "settings.io", title: "设置文件", desc: "导出到「下载」/ 导入设置备份(.mcsettings,不含密钥);双击备份文件也能导入", kind: kNone, right: func(a *App, c *ui.Context) {
				ui.Row(c).Gap(8).Children(func() {
					kit.Btn(c, "导出", kit.BtnOpt{Small: true, Icon: "download"}).OnClick(func() { a.exportSettingsJSON() })
					kit.Btn(c, "导入…", kit.BtnOpt{Small: true, Icon: "upload"}).OnClick(func() { a.askImportSettings() })
				})
			}},
		}},
		{title: "运行模式", rows: []setRow{
			restart(rSeg("adv.runmode", "真实 / 演示", "演示使用沙盒项目;切换后会重启", 0, "真实", "演示")),
		}},
		{title: "重置", rows: []setRow{
			rCustom("恢复默认客户端偏好", "恢复主题、快捷键和编辑器设置;不移除最近项目", func(a *App, c *ui.Context) {
				kit.Btn(c, "恢复默认…", kit.BtnOpt{Small: true, Variant: kit.BtnDanger}).OnClick(func() {
					a.prefs.ResetAll()
					a.set = settingsState{}
					a.applyPrefs()
					a.flash("已恢复默认设置")
				})
			}),
		}},
	}},

	{id: "about", title: "关于", icon: "info", groups: []setGroup{
		{body: aboutCard},
		aboutUpdateGroup(),
		{rows: []setRow{
			rCustom("许可", "", func(a *App, c *ui.Context) { ui.Text(c, "MIT").TextColor(a.tk.Tx3) }),
			rCustom("开源致谢", "使用到的第三方库与许可", func(a *App, c *ui.Context) {
				ui.ButtonBase(c).Cursor(ui.CursorPointer).OnClick(func() { openURL(product.RepositoryURL) }).Children(func() {
					kit.Ic(c, "chevR", kit.S12).TextColor(a.tk.Tx4)
				})
			}),
			rCustom("在 GitHub 上查看", "发行说明与问题反馈", func(a *App, c *ui.Context) {
				ui.ButtonBase(c).Cursor(ui.CursorPointer).OnClick(func() { openURL(product.RepositoryURL) }).Children(func() {
					kit.Ic(c, "ext", kit.S12).TextColor(a.tk.Tx4)
				})
			}),
		}},
	}},
}

func termShellRows() []setRow {
	if runtime.GOOS == "windows" {
		return []setRow{
			rFld("term.shell", "Shell 程序", "留空使用 PowerShell，没有时用 cmd;也可以指定 .exe 路径", "", 160, true, "PowerShell"),
			rFld(pTermShellArgs, "Shell 参数", "追加到 shell 后的参数(按空格拆分)", "", 200, true, "如 -NoProfile"),
			rTog("term.cwd", "在项目目录启动", "", true),
			rFld(pTermEnv, "环境变量", "每行 KEY=VALUE,启动终端时注入(不含密钥)", "", 220, true, "FOO=bar"),
		}
	}
	return []setRow{
		rFld("term.shell", "Shell 程序", "留空使用环境变量 $SHELL;失焦或回车应用", "", 160, true, "跟随 $SHELL"),
		rFld(pTermShellArgs, "Shell 参数", "追加到 shell 后的参数(简单空格拆分;复杂启动请写脚本)", "", 200, true, "如 -i"),
		rTog("term.login", "登录 shell", "为 shell 加 -l", true),
		rTog("term.cwd", "在项目目录启动", "", true),
		rTog("term.shellIntegration", "Shell 集成 (OSC 133)", "命令成败装饰与点击复制输出;关闭后不再自动 source 集成脚本", true),
		rFld(pTermEnv, "环境变量", "每行 KEY=VALUE,启动终端时注入(不含密钥)", "", 220, true, "FOO=bar"),
	}
}

func aboutUpdateGroup() setGroup {
	if runtime.GOOS != "darwin" {
		return setGroup{}
	}
	return setGroup{title: "更新", rows: []setRow{
		rTog("about.autoUpdate", "自动下载更新", "发现新版本时自动下载,重启后生效", true),
		rSeg("about.channel", "更新通道", "", 0, "稳定", "测试"),
	}}
}

// ignoreArea 是「忽略规则」的多行输入(同时作用于文件树、搜索与文件监视)。
func ignoreArea(a *App, c *ui.Context) {
	t := a.tk
	if a.set.bufs == nil {
		a.set.bufs = map[string]*string{}
	}
	const key = "editor.ignore"
	buf, ok := a.set.bufs[key]
	if !ok {
		s := a.prefs.Str(key, "target\nnode_modules\n.git\ndist")
		buf = &s
		a.set.bufs[key] = buf
	}
	ui.Column(c).Padding(10, 12).Gap(6).Children(func() {
		in := ui.TextArea(c.Key("ign"), buf).Height(80).Font(theme.CodeFont()).FontSize(theme.FsCap + .5)
		in.OnChange(func() { a.updateSettingText(key, *buf) })
		ui.Text(c, "同时作用于文件树、搜索与文件监视").FontSize(theme.FsCap).TextColor(t.Tx3)
	})
}

// aboutCard 是「关于」顶部的版本卡。
func aboutCard(a *App, c *ui.Context) {
	t := a.tk
	ui.Column(c).Padding(22).Gap(6).AlignItems(ui.Center).Children(func() {
		// 横版锁定版式(与 README 顶部同一个版式);四周留 tile/4 的安全留白
		ui.Box(c).Padding(13).Margin(0, 0, 2, 0).Children(func() { a.brandLockup(c, 52, false) })
		ui.Text(c, "版本 "+Version).TextColor(t.Tx3)
		if runtime.GOOS == "windows" {
			ui.Text(c, windowsUpdateHint).FontSize(theme.FsCap).TextColor(t.Tx3)
		} else if runtime.GOOS == "linux" {
			ui.Text(c, linuxUpdateHint).FontSize(theme.FsCap).TextColor(t.Tx3)
		} else if hint, ok := a.updAboutHint(); ok {
			col := t.Ok
			ic := "okc"
			if a.updSt.Phase == updFail || a.updSt.Phase == updNetErr {
				col, ic = t.Err, "errc"
			} else if a.updSt.Phase == updDownload || a.updSt.Phase == updVerify || a.updSt.Phase == updUnpack || a.updSt.Phase == updChecking {
				col, ic = t.Ac, "download"
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Height(16).Children(func() {
				kit.Ic(c, ic, kit.S12).TextColor(col)
				ui.Text(c, hint).FontSize(theme.FsCap).TextColor(col)
			})
			// 失败时把原因与下一步写出来(原先只有一个红色标题,不知道该怎么办)
			if (a.updSt.Phase == updFail || a.updSt.Phase == updNetErr) && a.updSt.Msg != "" {
				ui.Text(c, a.updSt.Msg).FontSize(theme.FsCap).TextColor(t.Tx3).TextAlign(ui.Center).MaxWidth(360)
			}
		} else {
			// 还没检查过:不能说「已是最新」,如实提示并引导点「检查更新」。
			ui.Row(c).Gap(6).AlignItems(ui.Center).Height(16).Children(func() {
				kit.Ic(c, "info", kit.S12).TextColor(t.Tx3)
				ui.Text(c, "尚未检查更新").FontSize(theme.FsCap).TextColor(t.Tx3)
			})
		}
		ui.Row(c).Gap(8).Margin(6, 0, 0, 0).Children(func() {
			switch runtime.GOOS {
			case "windows":
				kit.Btn(c, "查看源代码", kit.BtnOpt{Icon: "ext"}).OnClick(func() { a.openURL(product.RepositoryURL) })
			case "linux":
				kit.Btn(c, "打开发布页", kit.BtnOpt{Icon: "ext"}).OnClick(a.checkUpdateAsync)
			default:
				kit.Btn(c, "检查更新", kit.BtnOpt{Icon: "refresh"}).OnClick(func() {
					a.checkUpdateAsync()
					if h, ok := a.updAboutHint(); ok {
						a.flash(h)
					} else {
						a.flash("正在检查更新…")
					}
				})
			}
			kit.Btn(c, "复制版本信息", kit.BtnOpt{Variant: kit.BtnGhost, Icon: "copy"}).OnClick(func() {
				a.copyOut(product.Name + " " + Version)
				a.flash("已复制版本信息")
			})
		})
	})
}

// Version 是显示用的版本号(构建时可用 -ldflags 覆盖)。
var Version = "0.2.1-mygo"

// fmtPerfDur 把耗时写成易读形式:不足 1 秒用毫秒(两位小数),否则用秒(两位小数)。
func fmtPerfDur(d time.Duration) string {
	if d >= time.Second {
		return fmt.Sprintf("%.2f s", d.Seconds())
	}
	return fmt.Sprintf("%.2f ms", float64(d)/float64(time.Millisecond))
}
