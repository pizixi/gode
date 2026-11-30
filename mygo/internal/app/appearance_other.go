//go:build !windows

package app

import (
	"runtime"

	"gode/internal/macos"
)

func desktopIsDark() bool { return macos.SystemIsDark() }

func (a *App) InitNativeAppearance() {}
func (a *App) syncNativeAppearance() {}
func systemFrostSupported() bool     { return runtime.GOOS == "darwin" }
