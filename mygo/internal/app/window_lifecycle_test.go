package app

import (
	"path/filepath"
	"testing"

	"gode/internal/product"
	"gode/internal/projects"
)

func TestNativeWindowTitleUsesProjectContext(test *testing.T) {
	app := New(Options{Palette: "paper", Scheme: "a"})
	if title := app.NativeWindowTitle(); title != product.Name {
		test.Fatalf("无目录时应显示 %s，实际 %q", product.Name, title)
	}
	app.proj = filepath.Join(test.TempDir(), "目录名")
	if title := app.NativeWindowTitle(); title != "目录名" {
		test.Fatalf("应显示目录名，实际 %q", title)
	}
	app.ws = &projects.Workspace{Name: "多根工作区"}
	if title := app.NativeWindowTitle(); title != "多根工作区" {
		test.Fatalf("应显示工作区名，实际 %q", title)
	}
}
