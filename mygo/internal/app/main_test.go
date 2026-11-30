package app

import (
	"os"
	"testing"

	"gode/internal/demo"
)

// 编辑器 / 搜索类测试依赖沙盒里的多语言与边界文件;Git 极端数据仍默认关闭,需要时用 stressDemo(t)。
func TestMain(m *testing.M) {
	demo.SetSandboxExtras(true)
	// 隔离真实数据目录，避免测试读取或修改开发机上的设置。
	home, err := os.MkdirTemp("", "mc-app-test-home-")
	if err == nil {
		os.Setenv("HOME", home)
		os.Setenv("USERPROFILE", home)
		os.Setenv("GODE_HOME", home)
	}
	code := m.Run()
	if err == nil {
		os.RemoveAll(home)
	}
	os.Exit(code)
}
