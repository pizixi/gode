package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/workspace"
)

func TestFileTabsShowFullPathOnlyOnHover(test *testing.T) {
	app := New(Options{Demo: true})
	root := test.TempDir()
	model := app.ide
	model.useFS(workspace.NewWithExternal(workspace.NewMulti("示例工作区", []workspace.Root{
		{Name: "后端", FS: workspace.NewOS(filepath.Join(root, "api"))},
		{Name: "前端", FS: workspace.NewOS(filepath.Join(root, "web"))},
	})), nil, nil)
	external := filepath.Join(root, "第三方依赖", "src", "main.go")
	if !strings.HasSuffix(tabListDir(external), "第三方依赖/src") {
		test.Fatal("全部标签菜单应能区分项目外同名文件所在的目录")
	}
	samples := []struct{ path, full string }{
		{"后端/src/main.go", filepath.Join(root, "api", "src", "main.go")},
		{"前端/src/main.go", filepath.Join(root, "web", "src", "main.go")},
		{external, external},
	}
	for _, sample := range samples {
		tab := &ideTab{id: sample.path, path: sample.path, diskRO: sample.path == external}
		model.addTab(tab)
		if app.tabTitle(tab) != "main.go" {
			test.Fatalf("同名标签不应拼入目录：%q", app.tabTitle(tab))
		}
	}
	model.tabs[0].pinned = true
	model.tabs[1].preview = true
	tester := ui.NewTester(app.etabs, 840, 120)
	tester.Frame()
	for _, sample := range samples {
		if tester.HasText(sample.full) {
			test.Fatalf("悬停前不应显示完整路径：%q", sample.full)
		}
	}
	for _, sample := range samples {
		var bounds ui.Rect
		for _, item := range tester.AccessAll() {
			if item.Role == ui.RoleButton && item.Description == sample.full && !item.Offscreen {
				bounds = item.Bounds
				break
			}
		}
		if bounds.W == 0 {
			test.Fatalf("找不到对应路径的标签：%q", sample.full)
		}
		x, y := bounds.X+min(36, bounds.W/2), bounds.Y+bounds.H/2
		tester.Move(x, y)
		tester.Advance(time.Second)
		if !tester.HasText(sample.full) {
			test.Fatalf("悬停应显示这个标签的完整路径：%q", sample.full)
		}
		tester.ClickAt(x, y)
		if model.active != sample.path {
			test.Fatalf("同名标签应按各自路径切换：得到 %q，希望 %q", model.active, sample.path)
		}
	}
}

// tabCenter 取某标签(标签条一行里、名字含 name 的可访问项)的中心点。
func tabCenter(t *testing.T, tt *ui.Tester, name string) (float32, float32) {
	t.Helper()
	for _, i := range tt.AccessAll() {
		if strings.Contains(i.Name, name) && !i.Offscreen && i.Bounds.Y >= 30 && i.Bounds.Y < 50 && i.Bounds.H > 20 {
			return i.Bounds.X + i.Bounds.W/2, i.Bounds.Y + i.Bounds.H/2
		}
	}
	t.Fatalf("找不到标签 %s", name)
	return 0, 0
}

// 鼠标中键:在标签上按下再抬起关闭该标签;按下与抬起不在同一标签不关。
func TestMiddleClickClosesTab(t *testing.T) {
	a, tt := demoIDE(t)
	d := a.ide
	d.tabs, d.active = nil, ""
	for _, p := range []string{"README.md", "docs/guide.md", "src/router.rs"} {
		d.openFile(p, true)
	}
	tt.Frame()
	tt.Advance(time.Second) // 等形态切换的宽度过渡走完
	tt.Frame()
	// 按下与抬起不在同一标签:不关
	rx, ry := tabCenter(t, tt, "router.rs")
	gx, gy := tabCenter(t, tt, "guide.md")
	tt.PressButton(2, rx, ry)
	tt.ReleaseButton(2, gx, gy)
	tt.Frame()
	if len(d.tabs) != 3 {
		t.Fatalf("按下与抬起不在同一标签不应关闭:%d 个标签", len(d.tabs))
	}
	tt.PressButton(2, gx, gy)
	tt.ReleaseButton(2, gx, gy)
	tt.Frame()
	if d.tab("docs/guide.md") != nil || len(d.tabs) != 2 {
		t.Fatalf("中键应关闭 guide.md:%d 个标签", len(d.tabs))
	}
}

// 「全部标签」弹层:列出所有标签,点一行切换并关闭弹层。
func TestTabListPopup(t *testing.T) {
	a, tt := demoIDE(t)
	d := a.ide
	d.tabs, d.active = nil, ""
	for _, p := range []string{"README.md", "docs/guide.md", "src/router.rs"} {
		d.openFile(p, true)
	}
	a.popup = etabListKey
	tt.Frame()
	tt.Frame()
	if d.active != "src/router.rs" {
		t.Fatalf("前提:当前标签应是最后打开的:%s", d.active)
	}
	if got := tabListDir("docs/guide.md"); got != "docs" {
		t.Fatalf("目录:%q", got)
	}
	if tabListDir("README.md") != "" {
		t.Fatal("根目录下的文件不显示目录")
	}
	if got := tabListDir("/Users/x/.claude/memory/a.md"); !strings.HasSuffix(got, ".claude/memory") {
		t.Fatalf("绝对路径目录:%q", got)
	}
}
