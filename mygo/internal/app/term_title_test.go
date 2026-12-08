package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"gode/internal/demo"
	"gode/internal/kit"
	"gode/internal/theme"
)

func TestTermTabTitlePathMiddle(t *testing.T) {
	raw := "~/Users/me/Projects/router-demo/src"
	got := termTabTitle(raw, 120)
	if !strings.Contains(got, "…") {
		t.Fatalf("长路径应中间省略: %q", got)
	}
	if !strings.HasPrefix(got, "~") || !strings.HasSuffix(got, "src") {
		t.Fatalf("应保留首尾: %q", got)
	}
}

func TestTermNormalizeCommandBasename(t *testing.T) {
	raw := "/opt/homebrew/bin/cargo test --all"
	got := termNormalizeTitle(raw)
	if !strings.HasPrefix(got, "cargo ") {
		t.Fatalf("应取 basename: %q", got)
	}
}

func TestTermTabWidthsCompress(t *testing.T) {
	texts := []string{"终端一", "终端二很长很长", "三"}
	// 可用区放得下:总宽不超出,单个不低于下限
	widths := termTabWidths(texts, 260)
	var sum float32
	for _, w := range widths {
		if w < termTabMinW {
			t.Fatalf("宽度不应低于 min: %v", w)
		}
		sum += w
	}
	if sum > 260+1 {
		t.Fatalf("总宽应不超过可用区: %v > 260", sum)
	}
	// 3 × 下限都放不下:每个压到下限,剩下的靠横向滚动
	for _, w := range termTabWidths(texts, 200) {
		if w != termTabMinW {
			t.Fatalf("放不下时应压到下限 %v,得 %v", termTabMinW, w)
		}
	}
}

func TestTermSingleTabFitsPanel(test *testing.T) {
	app := New(Options{Palette: "paper", Scheme: "a", Demo: true})
	app.EditorDemo("termtabs:1")
	tester := ui.NewTester(func(context *ui.Context) {
		ui.Column(context).Fill().Children(func() { app.bottomPanelBody(context, 172) })
	}, 720, 220)

	for _, panelWidth := range []int{720, 360, 720} {
		tester.SetSize(panelWidth, 220)
		tester.Frame()
		title, ok := tester.Find(demo.TermSingleTabTitle)
		if !ok || title.W <= 0 {
			test.Fatalf("面板宽 %d 时应显示单终端标题：%+v", panelWidth, title)
		}
		if (title.W > termTabMaxW) != (panelWidth == 720) {
			test.Fatalf("标题应随可用宽度伸缩：面板 %d，标题 %.1f", panelWidth, title.W)
		}
		right := title.X + title.W
		for _, label := range []string{"请先打开项目文件夹", "更多操作", app.shortcutTip("最大化面板", "panelMax"), app.shortcutTip("关闭面板", "panel")} {
			control, ok := tester.Find(label)
			if !ok || control.W != theme.Px(20) || control.X < right || control.X+control.W > float32(panelWidth) {
				test.Fatalf("面板宽 %d 时按钮 %q 应保持完整且不重叠：%+v", panelWidth, label, control)
			}
			right = control.X + control.W
		}
	}
}

func TestTermTabRawTitlePriority(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.proj = "/tmp/demo"
	a.ide.tps = []*termPanel{{label: "自定义", demoTitle: "ignored", cwd: "/x"}}
	if got := a.termTabRawTitle(0); got != "自定义" {
		t.Fatalf("重命名优先: %q", got)
	}
	a.ide.tps[0].label = ""
	a.ide.tps[0].demoTitle = "OSC 标题"
	if got := a.termTabRawTitle(0); got != "OSC 标题" {
		t.Fatalf("demo/OSC 替身: %q", got)
	}
	a.ide.tps[0].demoTitle = ""
	if got := a.termTabRawTitle(0); got != "x" {
		t.Fatalf("启动目录 basename: %q", got)
	}
	a.ide.tps[0].cwd = ""
	if got := a.termTabRawTitle(0); got != "demo" {
		t.Fatalf("项目目录 basename: %q", got)
	}
}

func TestEllipsizeTailWidth(t *testing.T) {
	s := strings.Repeat("a", 40)
	got := ellipsizeTail(s, 80, termTitleFontSize)
	if kit.TextW(got, termTitleFontSize) > 80+0.5 {
		t.Fatalf("截断后仍超宽: %q", got)
	}
}

func TestTermTabsVerticalAuto(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.proj = "/tmp"
	a.ide.tps = []*termPanel{{}, {}}
	a.prefs.Set(pTermTabs, termTabAuto)
	if a.termTabsVertical(700) {
		// ok
	} else {
		t.Fatal("宽面板应竖向")
	}
	if a.termTabsVertical(500) {
		t.Fatal("窄面板应横向")
	}
	a.prefs.Set(pTermTabs, termTabHorz)
	if a.termTabsVertical(900) {
		t.Fatal("横向偏好应强制横向")
	}
}

// 明确选了「竖向」时,只有一个终端也要竖排(否则选了没有变化,像没生效);窄面板仍强制横向。
func TestTermTabsVerticalExplicitSingle(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.proj = "/tmp"
	a.ide.tps = []*termPanel{{}}
	a.prefs.Set(pTermTabs, termTabVert)
	if !a.termTabsVertical(700) {
		t.Fatal("明确选竖向时单终端也应竖排")
	}
	if a.termTabsVertical(500) {
		t.Fatal("窄面板仍应强制横向")
	}
	a.prefs.Set(pTermTabs, termTabAuto)
	if a.termTabsVertical(900) {
		t.Fatal("自动模式下单终端不竖排")
	}
}

func TestCloseOtherTermTabs(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.proj = "/tmp"
	a.ide.tps = []*termPanel{{}, {}, {}}
	a.closeOtherTermTabs(1)
	if len(a.ide.tps) != 1 || a.ide.tpSel != 0 {
		t.Fatalf("应只剩一个且选中索引回落: n=%d sel=%d", len(a.ide.tps), a.ide.tpSel)
	}
}

// 默认 OSC 标题「user@host:路径」只留路径;不是这个形态的(命令、邮箱样的单词)不动。
func TestTermNormalizeUserHostPrefix(t *testing.T) {
	cases := map[string]string{
		"demo@demo-MacBook-Pro:~/gode": "~/gode",
		"me@host: ~":                   "~",
		"vim main.go":                  "vim main.go",
		"ssh me@host:22":               "ssh me@host:22", // 冒号前有空格,不是标题前缀
		"me@host":                      "me@host",
	}
	for in, want := range cases {
		if got := termNormalizeTitle(in); got != want {
			t.Errorf("termNormalizeTitle(%q) = %q,想要 %q", in, got, want)
		}
	}
}

// 两个终端标题相同(同一目录开两个)时,后面的加序号;不同的、重命名过的不受影响。
func TestTermTabRawTitleDedupe(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.proj = "/tmp/demo"
	a.ide.tps = []*termPanel{{demoTitle: "~/proj"}, {demoTitle: "~/proj"}, {demoTitle: "~/other"}, {label: "~/proj"}}
	want := []string{"~/proj", "~/proj 2", "~/other", "~/proj 4"}
	for i, w := range want {
		if got := a.termTabRawTitle(i); got != w {
			t.Errorf("第 %d 个标题 = %q,想要 %q", i, got, w)
		}
	}
}

func TestBottomTerminalTitlesPreserveDedupeOrder(t *testing.T) {
	a := New(Options{})
	a.proj = "/tmp/demo"
	a.ide.tps = []*termPanel{
		{}, {}, {label: "demo 2"}, {demoTitle: "user@host:~/one"}, {label: "~/one"},
		{cwd: "/tmp/other"}, {cwd: "/tmp/other"},
	}
	want := []string{"demo", "demo 2", "demo 2 3", "user@host:~/one", "~/one 5", "other", "other 7"}
	if got := a.bottomTerminalTitles(len(a.ide.tps)); !slices.Equal(got, want) {
		t.Fatalf("标题去重顺序改变: %q，期望 %q", got, want)
	}
	if got := a.termDefaultName(6); got != "other 7" {
		t.Fatalf("重命名用的默认标题改变: %q", got)
	}
}
