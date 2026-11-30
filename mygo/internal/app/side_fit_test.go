package app

import "testing"

func TestFitPanelsSideRestore(t *testing.T) {
	app := New(Options{})
	app.fit.w = 1280
	app.winW = 700
	app.fitPanels()
	if app.sideOpen || !app.fit.side {
		t.Fatal("窄窗应自动收起导航栏")
	}
	app.winW = 1150
	app.fitPanels()
	if !app.sideOpen || app.fit.side {
		t.Fatal("变宽应恢复自动收起的导航栏")
	}
}
