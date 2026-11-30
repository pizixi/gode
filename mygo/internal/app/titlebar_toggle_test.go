package app

import "testing"

// 标题栏侧栏和底部面板开关在展开和关闭时都应能构建。
func TestTitlebarPanelTogglesBuild(t *testing.T) {
	a, tt := newTestApp(t)
	for _, on := range []bool{true, false} {
		a.sideOpen = on
		a.ide.bottomOpen = on
		tt.Frame()
	}
}
