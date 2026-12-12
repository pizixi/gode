package app

import (
	"slices"
	"testing"

	"gode/internal/lsp"
)

func TestWorkspaceLimitCompatibility(test *testing.T) {
	app := New(Options{})
	for _, sample := range []struct {
		stored any
		want   int
	}{
		{" 150 ", 150}, {1, 1}, {float64(projectFileLimit), projectFileLimit},
		{"0", defaultWorkspaceDiagLimit}, {12.5, defaultWorkspaceDiagLimit},
		{"5001", defaultWorkspaceDiagLimit}, {"abc", defaultWorkspaceDiagLimit},
	} {
		app.prefs.Update(map[string]any{pWorkspaceDiagLimit: sample.stored})
		if got := app.workspaceDiagLimit(); got != sample.want {
			test.Fatalf("设置 %v：期望 %d，得到 %d", sample.stored, sample.want, got)
		}
	}
	clean, ignored := importableSettings(map[string]any{pWorkspaceDiagLimit: "250"})
	app.applySettingsBackup("备份.mcsettings", clean)
	if ignored != 0 || app.workspaceDiagLimit() != 250 {
		test.Fatal("应接受旧版数字字符串备份")
	}
	if _, ignored := importableSettings(map[string]any{pWorkspaceDiagLimit: "-1"}); ignored != 1 {
		test.Fatal("应跳过无效的备份值")
	}
	app.set.scanLimitText, app.set.scanLimitDirty = "5001", true
	app.applyScanLimitInput()
	if app.workspaceDiagLimit() != 250 || !app.set.scanLimitDirty {
		test.Fatal("越界输入不能覆盖已应用的上限")
	}
	app.set.scanLimitText = "800"
	app.applyScanLimitInput()
	if app.prefs.Int(pWorkspaceDiagLimit, 0) != 800 || app.set.scanLimitDirty {
		test.Fatal("应将合法的扫描上限保存为整数")
	}
	app.resetPref(setRow{key: pWorkspaceDiagLimit})
	if app.prefs.Has(pWorkspaceDiagLimit) || app.workspaceDiagLimit() != defaultWorkspaceDiagLimit {
		test.Fatal("恢复默认应清除覆盖")
	}
}

func TestWorkspaceCandidatesDoNotStartServers(test *testing.T) {
	app := New(Options{})
	app.SetProject(test.TempDir())
	app.ide.filesCache = []string{"z.go", "not-a-source.unknown", "a.go"}
	if got := workspaceCandidates(test.Context(), app.ide.filesCache, false, nil); !slices.Equal(got, []string{"a.go", "z.go"}) || !slices.Equal(app.ide.filesCache, []string{"z.go", "not-a-source.unknown", "a.go"}) {
		test.Fatalf("筛选候选时不应启动语言服务器：%v", got)
	}
	spec := lsp.ForFile("a.go")
	key := app.proj + "|" + spec.ID
	session := &lspSess{root: app.proj, spec: spec, state: lspStarting}
	app.lspH.sess = map[string]*lspSess{key: session}
	app.setWorkspaceDiagLimit(1)
	app.lspWorkspaceScan()
	if state := app.lspH.wsScan[key]; state == nil || !state.Scanning || !slices.Equal(state.pending, []string{"a.go"}) {
		test.Fatal("只应为限额内的候选等待语言服务就绪")
	}
	app.setWorkspaceDiagLimit(2)
	if app.wsScanTruncatedAt() != 1 {
		test.Fatal("调整偏好不应改写前一次扫描的上限提示")
	}
	app.lspWorkspaceScan()
	if app.wsScanTruncatedAt() != 0 || len(app.lspH.wsScan[key].pending) != 2 {
		test.Fatal("恰好等于上限不应误报截断")
	}
	app.cancelWorkspaceDiag()
	if app.anyWsScanning() || app.lspH.wsScan[key].pending != nil {
		test.Fatal("取消后不应保留等待启动的任务")
	}
}

func TestLspWorkspaceScanBumpsGen(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.SetProject(t.TempDir())
	a.prefs.Set("lsp.workspaceDiag", true)
	gen := a.lspH.workspaceGen
	a.lspWorkspaceScan()
	if a.lspH.workspaceGen != gen+1 {
		t.Fatalf("启动扫描应递增 workspaceGen: %d -> %d", gen, a.lspH.workspaceGen)
	}
}
