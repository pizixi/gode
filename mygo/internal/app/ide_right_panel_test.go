package app

import "testing"

func TestRightPanelRetainsIndependentTerminal(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a", Demo: true})
	a.ide.bottomOpen, a.ide.bottomTab = true, "term"
	bottom := a.ide.tpc()
	a.toggleRightPanel()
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
	a.togglePanelMax()
	if a.rightPanelShown() || !a.visibleTerminal(bottom) || a.ide.rightTerm != right {
		t.Fatal("底部最大化应只暂时隐藏右侧面板")
	}
	a.togglePanelMax()
	a.endRightTerminal(right)
	if !a.rightPanelShown() || !right.detached.Load() || a.ide.rightTerm != nil || a.ide.tpc() != bottom || bottom.detached.Load() {
		t.Fatal("结束右侧会话应留下右侧空态与原来的底部会话")
	}
	a.startRightTerminal()
	right = a.ide.rightTerm
	a.closeTerm()
	if a.ide.rightTerm != nil || len(a.ide.tps) != 0 || !right.detached.Load() || !bottom.detached.Load() {
		t.Fatal("切换项目时应清理两处的终端会话")
	}
}

func TestRightPanelSizingKeepsWorkspaceWidth(t *testing.T) {
	a := New(Options{Palette: "paper", Scheme: "a"})
	a.ide.rightOpen = true
	a.wsW = 900
	if width, limit, overlay := a.rightPanelSize(a.wsW); width != 360 || limit != 600 || overlay || a.editorWidth() != 540 {
		t.Fatalf("宽工作区应默认停靠：宽 %v，上限 %v，浮层 %v，编辑器 %v", width, limit, overlay, a.editorWidth())
	}
	a.ly.rightPanel = 580
	a.wsW = 640
	if width, _, overlay := a.rightPanelSize(a.wsW); width != 340 || overlay || a.editorWidth() != 300 {
		t.Fatalf("应为编辑器留出 300 px：宽 %v，浮层 %v，编辑器 %v", width, overlay, a.editorWidth())
	}
	a.wsW = 480
	if width, _, overlay := a.rightPanelSize(a.wsW); width != 480 || !overlay || a.editorWidth() != a.wsW || a.ly.rightPanel != 580 {
		t.Fatalf("窄工作区应用浮层而不改首选宽度：宽 %v，浮层 %v，编辑器 %v", width, overlay, a.editorWidth())
	}
}
