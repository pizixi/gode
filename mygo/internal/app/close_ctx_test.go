package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func inputDown() ui.InputEvent { return ui.InputEvent{Kind: ui.InputPointerDown} }

// ⌘W 看你在哪:编辑器标签组里只关标签,标签关完 / 不在标签区域才关窗口。
func TestCloseHereByZone(t *testing.T) {
	a, tt := newTestApp(t)
	a.ide.tabs, a.ide.active = nil, ""
	a.ide.openFile("docs/guide.md", true)
	a.ide.openFile("docs/api.md", true)
	tt.Frame()

	a.ide.cz.zone = zoneOther // 人在导航栏
	if k := a.closeTarget(); k != closeWindow {
		t.Fatalf("不在标签区域应关窗口,得到 %s", k)
	}
	if n := len(a.ide.tabs); n != 2 {
		t.Fatalf("判断不应改动标签,剩 %d", n)
	}

	a.ide.cz.zone = zoneEditor
	if k := a.closeHere(); k != closeTab || len(a.ide.tabs) != 1 {
		t.Fatalf("在编辑区应只关当前标签:%s,剩 %d", k, len(a.ide.tabs))
	}
	if k := a.closeHere(); k != closeTab || len(a.ide.tabs) != 0 {
		t.Fatalf("第二次仍关标签:%s,剩 %d", k, len(a.ide.tabs))
	}
	if k := a.closeHere(); k != closeWindow {
		t.Fatalf("标签关完后应关窗口,得到 %s", k)
	}
}

// 终端:两个及以上关当前终端标签;只剩一个时收起面板、不结束 shell。
func TestCloseHereTerminal(t *testing.T) {
	a, tt := newTestApp(t)
	a.ide.bottomOpen, a.ide.bottomTab = true, "term"
	a.ide.tps = []*termPanel{{}, {}}
	a.ide.tpSel = 1
	tt.Frame()
	a.ide.cz.zone = zonePanel
	if k := a.closeHere(); k != closeTermT || len(a.ide.tps) != 1 {
		t.Fatalf("应关当前终端标签:%s,剩 %d", k, len(a.ide.tps))
	}
	if k := a.closeHere(); k != closePanel || a.ide.bottomOpen || len(a.ide.tps) != 1 {
		t.Fatalf("只剩一个终端应收起面板:%s open=%v 剩 %d", k, a.ide.bottomOpen, len(a.ide.tps))
	}
	if a.ide.cz.zone != zoneEditor {
		t.Fatal("面板收起后位置应回到编辑器标签组")
	}
}

// 拆分后关闭最后一个标签，一次操作就应回到另一组。
func TestCloseHereSplit(t *testing.T) {
	a, tt := newTestApp(t)
	a.ide.tabs, a.ide.active = nil, ""
	a.ide.openFile("docs/guide.md", true)
	a.splitEditor(1) // 次组打开同一文件,焦点在次组
	tt.Frame()
	a.ide.cz.zone = zoneEditor
	keep := a.ide.curOn(0)
	if k := a.closeHere(); k != closeTab || len(a.ide.tabs2) != 0 || len(a.ide.tabs) != 1 {
		t.Fatalf("应只关次组的标签:%s 主 %d 次 %d", k, len(a.ide.tabs), len(a.ide.tabs2))
	}
	tt.Frame()
	if a.ide.splitDir != 0 || a.ide.paneSel != 0 || a.ide.cur() != keep || a.closeTarget() != closeTab {
		t.Fatal("关闭次组最后一个标签后应立即回到主组")
	}
}

func TestCloseLastTabKeepsOtherPane(t *testing.T) {
	for _, dir := range []int8{1, 2} {
		for _, pane := range []int8{0, 1} {
			a := newFilterApp()
			d := a.ide
			d.openFile("src/router.rs", true)
			a.splitEditor(dir)
			d.paneSel = 1 - pane
			d.openFile("docs/guide.md", true)
			keep := d.cur()
			keep.st.Insert("保留编辑")
			d.strips[1-pane].scroll.X = 42
			d.paneSel = pane
			d.openFile("README.md", true)
			a.closeCurTab()
			if d.splitDir != dir || d.cur().path != "src/router.rs" {
				t.Fatal("组内还有标签时不应合并")
			}
			a.closeTabOnPane("src/router.rs", pane)
			if d.splitDir != 0 || d.paneSel != 0 || d.cur() != keep || !keep.dirty() ||
				len(d.tabs) != 2 || len(d.tabs2) != 0 || d.active2 != "" || d.strips[0].scroll.X != 42 {
				t.Fatalf("方向 %d 关闭组 %d 后未完整保留另一组", dir, pane)
			}
		}
	}
}

func TestCloseSplitTabsWaitsForConfirmation(t *testing.T) {
	a := newFilterApp()
	d := a.ide
	d.openFile("src/router.rs", true)
	keep := d.cur()
	a.splitEditor(1)
	d.openFile("docs/guide.md", true)
	d.cur().st.Insert("未保存")
	closeAll := func() { a.closeTabsWhere(func(*ideTab) bool { return false }) }
	closeAll()
	if a.pd.leave == nil || d.splitDir == 0 || len(d.tabs2) != 2 {
		t.Fatal("确认关闭前应保留两组")
	}
	a.closeProjDlg()
	if d.splitDir == 0 || len(d.tabs2) != 2 || !d.cur().dirty() {
		t.Fatal("取消关闭应保留原布局和编辑内容")
	}
	closeAll()
	a.saveBeforeLeaving(a.pd.leave)
	if d.splitDir != 0 || len(d.tabs) != 1 || d.cur() != keep {
		t.Fatal("保存并关闭全部应只关闭焦点组")
	}
}

func TestCloseFileInBothPanes(t *testing.T) {
	a := newFilterApp()
	d := a.ide
	d.openFile("src/router.rs", true)
	a.splitEditor(1)
	d.openFile("docs/guide.md", true)
	keep := d.cur()
	d.closeTab("src/router.rs")
	if d.splitDir != 0 || len(d.tabs) != 1 || d.cur() != keep {
		t.Fatal("跨组关闭同一文件时应保留其他文件")
	}
}

// 未保存的标签:⌘W 先确认,不直接丢修改。
func TestCloseHereDirtyAsks(t *testing.T) {
	a, tt := newTestApp(t)
	a.ide.tabs, a.ide.active = nil, ""
	a.ide.openFile("docs/guide.md", true)
	tt.Frame()
	tb := a.ide.cur()
	if tb == nil || tb.buf == nil {
		t.Skip("演示沙盒里没有可编辑的 guide.md")
	}
	tb.saved = tb.buf.String() + "x" // 造出「与已保存内容不同」
	a.ide.cz.zone = zoneEditor
	if k := a.closeHere(); k != closeTab || len(a.ide.tabs) != 1 {
		t.Fatalf("未保存时不应直接关:%s,剩 %d", k, len(a.ide.tabs))
	}
}

// 「你在哪」:焦点换区域、刚点开标签会跟过去;离上次输入很久才出现的标签不改变位置。
func TestZoneSync(t *testing.T) {
	a, tt := newTestApp(t)
	a.ide.tabs, a.ide.active = nil, ""
	tt.Frame()
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	a.SetClock(func() time.Time { return now })

	a.zoneObserve(zoneOther)(inputDown()) // 点了文件树
	a.ide.openFile("docs/guide.md", true)
	tt.Frame()
	if a.ide.cz.zone != zoneEditor {
		t.Fatal("刚点开的标签应把位置带到编辑器标签组")
	}

	a.zoneObserve(zoneOther)(inputDown()) // 回到导航栏
	now = now.Add(5 * time.Second)
	a.ide.openFile("docs/api.md", true) // 过了很久才出现的标签:不是这次点击开的
	tt.Frame()
	if a.ide.cz.zone != zoneOther {
		t.Fatal("不是用户刚点开的标签不应改变位置")
	}
}
