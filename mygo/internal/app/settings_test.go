package app

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/prefs"
)

func settingsApp(t *testing.T, tab string) (*App, *ui.Tester, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.json")
	a := New(Options{Palette: "paper", Scheme: "a", FakeLights: true, Prefs: prefs.Open(path)})
	a.SetSettings(tab, "")
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	return a, tt, path
}

// 点主题卡立即换主题并落盘;「恢复默认」把它还原。
func TestSettingsThemeCardAppliesAndPersists(t *testing.T) {
	a, tt, path := settingsApp(t, "appearance")
	if err := tt.Click("雾霭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pal.ID != "mist" {
		t.Fatalf("应换成雾霭,得到 %s", a.pal.ID)
	}
	if got := prefs.Open(path).Str(kTheme, ""); got != "mist" {
		t.Fatalf("主题应落盘,读到 %q", got)
	}
}

func TestSettingsNumericBounds(test *testing.T) {
	store := prefs.Memory()
	store.Update(map[string]any{kRadius: 3, kDensity: -1, pEdFont: 0, pTermFont: 24, pTermScrollback: "900"})
	app := New(Options{Prefs: store})
	if app.radius != 1 || app.density != 1 || store.Has(pEdFont) || store.Int(pTermFont, 0) != 24 || app.termScrollback() != 900 {
		test.Fatal("越界项应恢复默认，合法边界和旧回看设置应保留")
	}
	raw, err := prefs.DecodeObject([]byte(`{"appearance.radius":2,"appearance.density":-1,"editor.fontSize":12.5,"term.fontSize":null,"editor.autosave":"1","term.scrollback":"1000"}`))
	if err != nil {
		test.Fatal(err)
	}
	clean, dropped := importableSettings(raw)
	app.applySettingsBackup("配置.mcsettings", clean)
	if dropped != 4 || app.radius != 2 || app.density != 1 || store.Int(pTermFont, 0) != 24 || app.termScrollback() != 1000 {
		test.Fatalf("应仅导入有效偏好，实际忽略 %d 项", dropped)
	}
}

func TestSettingTextCoalescesAndFlushes(test *testing.T) {
	path := filepath.Join(test.TempDir(), "settings.json")
	app := New(Options{Prefs: prefs.Open(path), Screen: ScreenSettings})
	now := time.Unix(100, 0)
	app.SetClock(func() time.Time { return now })
	tester := ui.NewTester(app.settingSaveTick, 320, 240)
	row := setRow{key: pScmDiffMax, kind: kField, def: "512 KB"}
	app.setPref(row, "1")
	now = now.Add(settingTextDelay / 2)
	app.setPref(row, "1 MB")
	now = now.Add(settingTextDelay / 2)
	tester.Frame()
	if app.prefStr(row) != "1 MB" || prefs.Open(path).Has(row.key) {
		test.Fatal("输入应立即可读，但不能按第一次输入的截止时间提前写盘")
	}
	now = now.Add(settingTextDelay / 2)
	tester.Frame()
	if prefs.Open(path).Str(row.key, "") != "1 MB" || app.settingSave.saved != app.settingSave.revision {
		test.Fatal("应合并写入最后一次输入")
	}
	app.resetPref(row)
	app.closeSettings()
	tester.Frame()
	if prefs.Open(path).Has(row.key) {
		test.Fatal("离开设置页时应立即保存恢复默认的操作")
	}
	app.updateSettingText(row.key, "2 MB")
	continued := false
	app.afterSettingsSaved(func() { continued = prefs.Open(path).Str(row.key, "") == "2 MB" })
	if !continued || !app.settingSave.due.IsZero() {
		test.Fatal("重启前应先保存最后一次输入再继续")
	}
	app.updateSettingText(row.key, "3 MB")
	app.SavePendingSettingPrefs()
	if prefs.Open(path).Str(row.key, "") != "3 MB" {
		test.Fatal("退出时应补写尚未到期的输入")
	}
}

func TestSettingRestartWaitsForOtherSaves(test *testing.T) {
	for _, subject := range []string{"窗口外观", "快捷键"} {
		test.Run(subject, func(test *testing.T) {
			dir := filepath.Join(test.TempDir(), "配置")
			path := filepath.Join(dir, "settings.json")
			app := New(Options{Prefs: prefs.Open(path)})
			if err := os.WriteFile(dir, nil, 0o600); err != nil {
				test.Fatal(err)
			}
			switch subject {
			case "窗口外观":
				app.changeWindowAppearance(map[string]any{kWindowOpacity: 85})
			case "快捷键":
				app.prefs.Update(map[string]any{prefKeyShortcut("test"): "Ctrl+K"})
				app.set.kbRev++
				app.saveShortcuts()
			}
			restarted := false
			app.afterSettingsSaved(func() { restarted = true })
			if restarted || app.settingSave.afterSave != nil {
				test.Fatal("保存失败时不应重启，也不应在稍后自动重启")
			}
			if err := os.Rename(dir, dir+".bak"); err != nil {
				test.Fatal(err)
			}
			app.afterSettingsSaved(func() { restarted = true })
			stored := prefs.Open(path)
			if !restarted || subject == "窗口外观" && stored.Int(kWindowOpacity, 0) != 85 || subject == "快捷键" && stored.Str(prefKeyShortcut("test"), "") != "Ctrl+K" {
				test.Fatal("重新发起重启时应先写回待保存的设置")
			}
		})
	}
}

// 密度与圆角实时改变令牌。
func TestSettingsDensityRadius(t *testing.T) {
	a, tt, _ := settingsApp(t, "appearance")
	base := a.tk.Scheme.RowH
	a.set.mainSt.Y = math.MaxFloat32
	tt.Frame()
	tt.Frame()
	if err := tt.Click("紧凑"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.density != 0 || a.tk.Scheme.RowH != base-2 {
		t.Fatalf("紧凑应让行高 -2:density=%d RowH=%v base=%v", a.density, a.tk.Scheme.RowH, base)
	}
	rk := a.tk.Scheme.RK
	if err := tt.Click("利落"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.tk.Scheme.RK >= rk {
		t.Fatalf("利落应缩小圆角倍率:%v → %v", rk, a.tk.Scheme.RK)
	}
}

// 搜索命中跨分类;点结果跳到对应分类并清空搜索。
func TestSettingsSearchJump(t *testing.T) {
	a, tt, _ := settingsApp(t, "appearance")
	hs := a.settingsHits("工作区级诊断")
	if len(hs) == 0 {
		t.Fatal("「工作区级诊断」应有命中")
	}
	found := false
	for _, h := range hs {
		found = found || h.tab == "lsp"
	}
	if !found {
		t.Fatal("应命中语言服务")
	}
	a.set.query = "工作区级诊断"
	tt.Frame()
	if err := tt.Click("工作区级诊断"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.setTab != "lsp" || a.set.query != "" {
		t.Fatalf("应跳到语言服务并清空搜索:tab=%s q=%q", a.setTab, a.set.query)
	}
}

// 需重启的项被改动后出现「需重启」条,值等于默认时消失。
func TestSettingsRestartBar(t *testing.T) {
	a, tt, _ := settingsApp(t, "advanced")
	r := setRow{key: "adv.runmode", def: 0, restart: true, kind: kSeg}
	a.setPref(r, 1)
	tt.Frame()
	if len(a.set.restart) != 1 {
		t.Fatal("应记下一项需重启")
	}
	a.setPref(r, 0)
	if len(a.set.restart) != 0 {
		t.Fatal("改回默认后不再需要重启")
	}
}

// 每个分类都能渲染(不 panic),且至少有一个分组。
func TestSettingsAllTabsRender(t *testing.T) {
	for _, tab := range settingsTabs {
		a, tt, _ := settingsApp(t, tab.id)
		tt.Frame()
		if a.setTab != tab.id || len(tab.groups) == 0 {
			t.Fatalf("分类 %s 异常", tab.id)
		}
	}
}

// 分组既有行又有自定义块时两者都要画出来(原先有块就丢掉了行)。
func TestSettingsGroupRowsAndBodyBothRender(t *testing.T) {
	_, tt, _ := settingsApp(t, "perf")
	for _, want := range []string{"日志级别", "诊断包"} {
		if !tt.HasText(want) {
			t.Fatalf("性能与诊断页缺少 %q", want)
		}
	}
}

// 改过又改回默认值的行不再算「已修改」(齿轮弹层等直接写键的入口会留下等于默认值的键)。
func TestRowChangedComparesDefault(t *testing.T) {
	a, _ := newTestApp(t)
	r := setRow{key: pTermFont, def: 12}
	if a.rowChanged(r) {
		t.Fatal("没写键不该算已修改")
	}
	a.prefs.Set(pTermFont, 14)
	if !a.rowChanged(r) {
		t.Fatal("值与默认不同应算已修改")
	}
	a.prefs.Set(pTermFont, 12)
	if a.rowChanged(r) {
		t.Fatal("值等于默认不该算已修改")
	}
}
