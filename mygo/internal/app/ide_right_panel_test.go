package app

import "testing"

func TestRightFilesKeepsTerminalAndLayout(test *testing.T) {
	app := New(Options{Demo: true})
	app.openRightTerminal()
	term := app.ide.rightTerm
	app.openRightFiles()
	if !app.rightFilesShown() || term == nil || app.visibleTerminal(term) || term.detached.Load() || term.focusIt {
		test.Fatal("切换到文件树应隐藏终端、释放输入焦点，但保留会话")
	}
	layout := app.captureProjectLayout()
	app.openRightTerminal()
	if app.rightFilesShown() || app.ide.rightTerm != term || !app.visibleTerminal(term) || len(app.ide.rightTerms) != 1 {
		test.Fatal("切回终端应恢复原会话，不新建 Shell")
	}
	restored := New(Options{})
	restored.proj = test.TempDir()
	restored.applyProjectRuntime(projectRuntime{Layout: layout, Right: savedTerminal{Labels: []string{"构建"}}})
	if !restored.rightFilesShown() || restored.ide.rightTerm == nil || restored.ide.rightTerm.label != "构建" {
		test.Fatal("恢复项目应保留后台终端标签，而不覆盖右侧文件树")
	}
}

func TestRightPanelRetainsIndependentTerminal(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a", Demo: true})
	a.ide.bottomOpen, a.ide.bottomTab = true, "term"
	bottom := a.ide.tpc()
	a.toggleRightPanel()
	if !a.rightPanelShown() || a.ide.rightTerm != nil || a.ide.rightView != "" {
		t.Fatal("显示右侧面板不应启动终端")
	}
	a.openRightTerminal()
	right := a.ide.rightTerm
	if right == bottom || !a.visibleTerminal(right) || !a.visibleTerminal(bottom) {
		t.Fatal("两处终端应同时显示且各用一个会话")
	}
	a.ide.cz.zone = zoneRightPanel
	if a.closeHere() != closeRightPanel || a.rightPanelShown() || right.detached.Load() || !a.visibleTerminal(bottom) {
		t.Fatal("在右侧执行关闭只应隐藏右侧面板")
	}
	a.toggleRightPanel()
	if a.ide.rightTerm != right {
		t.Fatal("重新打开应继续使用之前的右侧会话")
	}
	a.startRightTerminal()
	second := a.ide.rightTerm
	if second == right || len(a.ide.rightTerms) != 2 || !a.visibleTerminal(second) || a.visibleTerminal(right) || right.detached.Load() {
		t.Fatal("新建会话应选中新的标签并保留原会话")
	}
	right.find.query, right.st.Y = "历史输出", 64
	a.selectRightTerminal(right)
	if !a.visibleTerminal(right) || a.visibleTerminal(second) || right.find.query != "历史输出" || right.st.Y != 64 {
		t.Fatal("切换标签应还原对应会话的查找和回看位置")
	}
	a.openRightTerminal()
	if a.ide.rightTerm != right || len(a.ide.rightTerms) != 2 {
		t.Fatal("从视图入口打开应复用当前右侧会话")
	}
	a.togglePanelMax()
	if a.rightPanelShown() || !a.visibleTerminal(bottom) || a.ide.rightTerm != right {
		t.Fatal("底部最大化应只暂时隐藏右侧面板")
	}
	a.togglePanelMax()
	a.endRightTerminal(right)
	if a.ide.rightTerm != second || !right.detached.Load() || !a.visibleTerminal(second) {
		t.Fatal("结束当前会话应切换到相邻的会话")
	}
	a.endRightTerminal(second)
	if !a.rightPanelShown() || !second.detached.Load() || a.ide.rightTerm != nil || a.ide.tpc() != bottom || bottom.detached.Load() {
		t.Fatal("结束右侧会话应留下右侧空态与原来的底部会话")
	}
	a.startRightTerminal()
	right = a.ide.rightTerm
	a.startRightTerminal()
	second = a.ide.rightTerm
	a.replaceTerminal(second, "重试演示")
	replacement := a.ide.rightTerm
	if replacement == second || replacement.rightID != second.rightID || !second.detached.Load() || a.ide.rightTerms[1] != replacement {
		t.Fatal("重试应替换同一个标签内的会话")
	}
	a.closeTerm()
	if a.ide.rightTerm != nil || len(a.ide.rightTerms) != 0 || len(a.ide.tps) != 0 || !right.detached.Load() || !replacement.detached.Load() || !bottom.detached.Load() {
		t.Fatal("切换项目时应清理两处的终端会话")
	}
}

func TestRightTerminalTabsKeepActiveVisible(test *testing.T) {
	if start, end := rightTermTabRange(5, 4, 104); start != 4 || end != 5 {
		test.Fatalf("窄宽应保留激活项：%d 至 %d", start, end)
	}
	if start, end := rightTermTabRange(5, 3, 250); start != 1 || end != 4 {
		test.Fatalf("足够宽时应保留相邻标签：%d 至 %d", start, end)
	}
	if start, end := rightTermTabRange(3, 0, 360); start != 0 || end != 3 {
		test.Fatalf("宽面板应保留全部标签：%d 至 %d", start, end)
	}
}

func TestRightPanelSizingKeepsWorkspaceWidth(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.ide.rightOpen = true
	a.wsW = 900
	if width, limit, overlay := a.rightPanelSize(a.wsW); width != 360 || limit != 600 || overlay || a.editorWidth() != 540 {
		t.Fatalf("宽工作区应默认停靠：宽 %v，上限 %v，浮层 %v，编辑器 %v", width, limit, overlay, a.editorWidth())
	}
	a.ly.rightPanel = 880
	a.wsW = 1280
	if width, limit, overlay := a.rightPanelSize(a.wsW); width != 880 || limit != 980 || overlay || a.editorWidth() != 400 {
		t.Fatalf("宽工作区拖动应超过旧的 600 px 上限：宽 %v，上限 %v，浮层 %v，编辑器 %v", width, limit, overlay, a.editorWidth())
	}
	a.wsW = 640
	if width, _, overlay := a.rightPanelSize(a.wsW); width != 340 || overlay || a.editorWidth() != 300 {
		t.Fatalf("应为编辑器留出 300 px：宽 %v，浮层 %v，编辑器 %v", width, overlay, a.editorWidth())
	}
	a.wsW = 480
	if width, _, overlay := a.rightPanelSize(a.wsW); width != 480 || !overlay || a.editorWidth() != a.wsW || a.ly.rightPanel != 880 {
		t.Fatalf("窄工作区应用浮层而不改首选宽度：宽 %v，浮层 %v，编辑器 %v", width, overlay, a.editorWidth())
	}
}
