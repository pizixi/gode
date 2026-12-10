package main

import (
	"flag"
	"fmt"
	"image/png"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
	"gode/internal/app"
	"gode/internal/demo"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
)

func main() {
	if err := render(); err != nil {
		diag.L("shot").Error("渲染失败", "err", err)
		_, _ = os.Stderr.WriteString("无法生成截图：" + err.Error() + "\n")
		os.Exit(1)
	}
}

func render() error {
	palette := flag.String("theme", "paper", "主题 ID")
	scheme := flag.String("scheme", "a", "布局方案 a / b / c")
	screen := flag.String("screen", "work", "work 或 settings")
	tab := flag.String("tab", "appearance", "设置分类")
	searchSettings := flag.String("squery", "", "设置搜索")
	editorAction := flag.String("ed", "", "编辑器动作，与 GODE_ED 一致")
	search := flag.String("search", "", "搜索[|替换文本]")
	scm := flag.String("scm", "", "提交说明[|展开的提交]")
	quick := flag.String("quick", "", "快速选择器: branch 或 symbols，可带 :查询")
	command := flag.String("palette", "", "命令面板查询，_ 表示空查询")
	contextMenu := flag.String("context", "", "右键打开指定可见控件的菜单，如 src 或 ROUTER-DEMO")
	hoverTab := flag.String("hover-tab", "", "悬停完整路径对应的可见文件标签，如 /demo/router-demo/src/router.rs")
	definitionHover := flag.String("definition-hover", "", "按住 Ctrl/⌘ 悬停在窗口坐标 x,y（逻辑像素）")
	workspace := flag.Bool("ws", false, "使用演示的多根工作区")
	repository := flag.Int("repo", -1, "多根时指定活动仓库序号")
	stress := flag.Bool("stress", false, "使用演示的边界数据")
	noMotion := flag.Bool("nomotion", false, "关闭动效")
	width := flag.Int("w", 1280, "窗口宽度")
	height := flag.Int("h", 800, "窗口高度")
	scale := flag.Float64("scale", 2, "像素倍率")
	output := flag.String("o", "gode-shot.png", "输出 PNG 文件")
	flag.Parse()
	demo.SetStress(*stress)
	workbench := app.New(app.Options{Palette: *palette, Scheme: *scheme, Screen: app.Screen(*screen), FakeLights: true, Demo: true})
	workbench.SeedDemoExtras()
	if *noMotion {
		kit.SetMotion(false)
	}
	if *workspace {
		workbench.ActivateWorkspace("ws-fullstack")
		if *repository >= 0 {
			workbench.SetActiveRepoIndex(*repository)
		}
	}
	if *screen == "settings" {
		workbench.SetSettings(*tab, *searchSettings)
	}
	if *search != "" {
		query, replacement, replacing := strings.Cut(*search, "|")
		workbench.OpenSearch()
		workbench.SetSearch(query, replacement, replacing)
	}
	if *scm != "" {
		message, expanded, _ := strings.Cut(*scm, "|")
		workbench.OpenSCM()
		workbench.SetSCM(message, expanded)
	}
	tester := ui.NewTester(workbench.View, *width, *height)
	tester.SetLocale("zh-Hans")
	tester.SetScale(float32(*scale))
	tester.SetDark(theme.Find(*palette).Dark)
	tester.Frame()
	if *editorAction != "" {
		workbench.EditorDemo(*editorAction)
	}
	if *quick != "" {
		kind, query, _ := strings.Cut(*quick, ":")
		workbench.OpenQuick(kind, query)
	}
	if *command != "" {
		query := *command
		if query == "_" {
			query = ""
		}
		workbench.OpenPalette(query)
	}
	tester.Advance(800 * time.Millisecond)
	if *hoverTab != "" {
		found := false
		for _, item := range tester.AccessAll() {
			if item.Role == ui.RoleButton && item.Description == *hoverTab && !item.Offscreen && item.Bounds.W > 0 && item.Bounds.H > 0 {
				tester.Move(item.Bounds.X+min(10, item.Bounds.W/2), item.Bounds.Y+item.Bounds.H/2)
				tester.Advance(time.Second)
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("未找到指定完整路径的可见文件标签：%s", *hoverTab)
		}
	}
	if *definitionHover != "" {
		horizontal, vertical, found := strings.Cut(*definitionHover, ",")
		x, xErr := strconv.Atoi(strings.TrimSpace(horizontal))
		y, yErr := strconv.Atoi(strings.TrimSpace(vertical))
		if !found || xErr != nil || yErr != nil || x < 0 || y < 0 || x >= *width || y >= *height {
			return fmt.Errorf("-definition-hover 需要窗口内的整数坐标 x,y，当前窗口为 %d×%d", *width, *height)
		}
		tester.HoldModifiers(ui.Cmd)
		tester.Move(float32(x), float32(y))
	}
	if *contextMenu != "" {
		if err := tester.RightClick(*contextMenu); err != nil {
			return err
		}
	}
	outputFile, err := os.Create(*output)
	if err != nil {
		return err
	}
	encodeErr := png.Encode(outputFile, tester.Image())
	closeErr := outputFile.Close()
	if encodeErr != nil {
		return encodeErr
	}
	return closeErr
}
