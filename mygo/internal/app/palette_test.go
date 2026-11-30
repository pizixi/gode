package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// newTestApp 建一个带演示数据的应用与无窗口测试器。
func newTestApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	a := New(Options{Palette: "paper", Scheme: "a", FakeLights: true, Demo: true})
	a.SetClock(func() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC) })
	a.SeedDemoExtras()
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	return a, tt
}

func TestFuzzy(t *testing.T) {
	if fuzzy("zz", "main") != -1 {
		t.Fatal("不应匹配")
	}
	if fuzzy("rt", "router.rs") < 0 {
		t.Fatal("子序列应匹配")
	}
	if fuzzy("rou", "router.rs") <= fuzzy("rou", "xx_r_o_u") {
		t.Fatal("连续命中应得分更高")
	}
}

// 主题二级列表:回车进入,下移即时预览,Esc 还原;再进入后回车确认。
func TestPaletteThemeFlow(t *testing.T) {
	a, tt := newTestApp(t)
	a.OpenPalette("主题")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.pq.sub != "theme" {
		t.Fatalf("应进入主题列表,sub=%q", a.pq.sub)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if a.pal.ID == "paper" {
		t.Fatal("下移应即时预览别的主题")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.paletteOn || a.pal.ID != "paper" {
		t.Fatalf("Esc 应关闭并还原:on=%v pal=%s", a.paletteOn, a.pal.ID)
	}
	a.OpenPalette("主题")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	want := a.pal.ID
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.paletteOn || a.pal.ID != want || want == "paper" {
		t.Fatalf("回车应确认预览的主题:on=%v pal=%s want=%s", a.paletteOn, a.pal.ID, want)
	}
}

func stringsContains(s, sub string) bool {
	return len(sub) <= len(s) && (s == sub || len(s) > 0 && (containsSub(s, sub)))
}

func containsSub(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestPaletteGotoLineQuery(t *testing.T) {
	a, tt := newTestApp(t)
	a.ide.openFile("src/router.rs", true)
	a.OpenPalette(":9999")
	tt.Frame()
	found := false
	for _, it := range a.palItems() {
		if stringsContains(it.title, "转到第") {
			found = true
			it.run()
			break
		}
	}
	if !found {
		t.Fatal("查询 :9999 应出现转到行项")
	}
	tb := a.ide.cur()
	if tb.st.CursorPos().Line != tb.buf.LineCount()-1 {
		t.Fatalf("超界应夹到末行 %d", tb.st.CursorPos().Line)
	}
}

func TestPaletteOpenFile(t *testing.T) {
	a, tt := newTestApp(t)
	a.OpenPalette("main.rs")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.ide.cur() == nil || a.ide.cur().path != "src/main.rs" {
		t.Fatalf("应打开 src/main.rs:cur=%v", a.ide.cur())
	}
}

// 搜「主题」要能找到说明里写着主题的「设置:外观」,且标题命中的项排在前面。
func TestPaletteMatchesDescription(t *testing.T) {
	if descHit("主", "主题、布局") {
		t.Fatal("单字查询不该撞说明文字")
	}
	if !descHit("主题", "打开设置的「外观」:主题、布局方案、强调色。") || descHit("主题", "") {
		t.Fatal("两个字以上应命中说明文字,说明为空不命中")
	}
	a, tt := newTestApp(t)
	a.OpenPalette("主题")
	tt.Frame()
	titles := []string{}
	for _, it := range a.palItems() {
		titles = append(titles, it.title)
	}
	appearance := -1
	for i, s := range titles {
		if s == "设置:主题与布局" {
			appearance = i
		}
	}
	if appearance < 0 {
		t.Fatalf("搜「主题」应命中「设置:主题与布局」,实际 %v", titles)
	}
	if len(titles) == 0 || titles[0] != "主题:切换…" {
		t.Fatalf("标题命中的「主题:切换…」应排第一,实际 %v", titles)
	}
}

// 点面板外的遮罩要关闭命令面板(此前只闪一下,面板还留着);点面板里面不关。
func TestPaletteClickOutsideCloses(t *testing.T) {
	a, tt := newTestApp(t)
	a.OpenPalette("")
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !a.paletteOn {
		t.Fatal("应已打开")
	}
	tt.ClickAt(640, 118) // 面板内部的输入行(宽 620 居中,顶部留白 96,输入行高 44)
	tt.Frame()
	if !a.paletteOn {
		t.Fatal("点面板里面不应关闭")
	}
	tt.ClickAt(30, 780) // 面板外的遮罩
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.paletteOn {
		t.Fatal("点面板外应关闭命令面板")
	}
}
