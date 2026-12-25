package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"gode/internal/theme"
)

func (a *App) settingsPreview(c *ui.Context, id string) {
	switch id {
	case "tint":
		a.pvTint(c)
	case "typo":
		a.setPvShell(c, id, func() {
			markdown.View(c, "### 项目说明\n打开 `src/main.go` 查看程序入口。", a.mdOptions())
			a.pvNote(c, fmt.Sprintf("界面 %.1f · Markdown 正文 %.1f", theme.FsBody, a.mdTheme().FontSize))
		})
	case "width":
		a.pvWidth(c)
	}
}

func (a *App) setPvShell(c *ui.Context, key string, body func()) {
	t := a.tk
	ui.Column(c).Key("set-pv-"+key).Margin(8, 12, 10, 12).Padding(22, 14, 12, 14).Background(t.BG).Radius(t.RMd()).Border(1, t.Bd1).Clip().Children(func() {
		ui.Text(c, "预览").Absolute().Top(6).Right(9).FontSize(theme.FsMicro).TextColor(t.Tx4)
		body()
	})
}

func (a *App) pvNote(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(theme.FsCap).TextColor(a.tk.Tx3).LineHeight(1.45).Margin(8, 0, 0, 0)
}

func (a *App) pvWidth(c *ui.Context) {
	t := a.tk
	width := a.settingsContentWidth()
	widthPC := float32(100)
	if width > 0 {
		widthPC = min(100, width/10)
	}
	a.setPvShell(c, "width", func() {
		ui.Row(c).Justify(ui.Center).Padding(6, 0).Background(t.Sunken).Radius(t.RSm()).Children(func() {
			ui.Column(c).WidthPercent(widthPC).Gap(4).Children(func() {
				ui.Box(c).Height(8).WidthPercent(40).Radius(3).Background(t.Tx4)
				ui.Box(c).Height(7).Radius(3).Background(t.Fill3)
				ui.Box(c).Height(7).WidthPercent(62).Radius(3).Background(t.Fill3)
			})
		})
		a.pvNote(c, "窗口较窄时,设置内容自动收窄。")
	})
}
