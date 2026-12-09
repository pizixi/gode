package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/theme"
)

func (a *App) hasEditorProject() bool {
	return a.proj != "" || a.ws != nil || a.runDemo && a.ide.fs.Name() != ""
}

// wsRow 是起始页里的一行。
type wsRow struct {
	key, icon, title, sub string
	keys                  []string
	chev                  bool
	run                   func()
}

func (a *App) wsEmpty(c *ui.Context) {
	t := a.tk

	terms := []wsRow{
		{key: "term", icon: "terminal", title: "打开终端", sub: "打开项目文件夹后可启动终端", chev: true, run: a.newShortcutTerminal},
	}
	open := []wsRow{
		{key: "project", icon: "folder", title: "打开文件夹…", sub: "选择项目目录", run: a.pickProject},
		{key: "file", icon: "file", title: "打开文件…", sub: "编辑磁盘上的文件", run: a.pickFiles},
		{key: "files", icon: "folder", title: "文件", sub: "在导航栏浏览项目文件", chev: true, run: func() { a.nav, a.sideOpen = "files", true }},
		{key: "scm", icon: "branch", title: "源代码管理", sub: "暂存、提交、图谱", keys: []string{"⌃", "⇧", "G"}, run: a.OpenSCM},
		{key: "search", icon: "search", title: "在项目中搜索", keys: []string{"⇧", "⌘", "F"}, run: a.OpenSearch},
		{key: "quick", icon: "cmd", title: "命令面板", sub: "快速打开文件与命令", keys: []string{"⌘", "K"}, run: a.openPalette},
	}

	group := func(title string, rows []wsRow) {
		ui.Column(c).Gap(5).AlignItems(ui.Stretch).Children(func() {
			ui.Text(c, title).FontSize(theme.Px(10.5)).FontWeight(500).LetterSpacing(.3).TextColor(t.Tx3).Margin(0, 0, 0, 4)
			// Clip:行悬停时的底色贴着卡片边缘,不裁剪就会盖到圆角外面;Lift:流光下卡片是浮起的(软阴影 + 内高光)
			card := ui.Column(c).Radius(t.RMd()).Background(t.Raised).Border(1, t.Bd1).AlignItems(ui.Stretch).Clip()
			kit.Lift(card)
			card.Children(func() {
				for i, r := range rows {
					if i > 0 {
						ui.Box(c).Height(1).Background(t.Bd1).Shrink(0)
					}
					b := ui.ButtonBase(c.Key("wse-" + r.key)).Height(theme.Px(36)).PaddingX(12).Gap(10).AlignItems(ui.Center).
						Justify(ui.Start).Cursor(ui.CursorPointer).Transition(kit.Fade)
					if b.Hovered() {
						b.Background(t.Fill1)
					}
					b.OnClick(r.run)
					b.Children(func() {
						kit.Ic(c, r.icon, kit.S16).TextColor(t.Tx2).Shrink(0)
						ui.Text(c, r.title).FontWeight(500).TextColor(t.Tx1).SingleLine().Shrink(0)
						ui.Text(c, r.sub).FontSize(theme.FsCap).TextColor(t.Tx3).SingleLine().Grow(1).MinWidth(0)
						if len(r.keys) > 0 {
							kit.Kbd(c, r.keys...)
						} else if r.chev {
							kit.Ic(c, "chevR", kit.S12).TextColor(t.Tx4).Shrink(0)
						}
					})
				}
			})
		})
	}

	kit.VScroll(c).Key("ws-empty").Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Padding(22, 20).Gap(16).AlignItems(ui.Stretch).MaxWidth(560).MarginX(ui.Auto).Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, "开始编辑").FontSize(theme.FsTitle).FontWeight(600).TextColor(t.Tx1)
				ui.Text(c, "打开文件或文件夹开始编辑。").TextColor(t.Tx3).FontSize(theme.FsCap)
			})
			group("打开", open)
			group("终端", terms)
		})
	})
}
