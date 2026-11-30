package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"gode/internal/diag"
)

func openURL(url string) {
	if err := openSystemURL(url); err != nil {
		log.Warn("打开系统链接失败", "err", err)
	}
}

func openSystemURL(url string) error {
	if testing.Testing() {
		return nil
	}
	if err := mygo.Shell.OpenExternal(url); err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), url, "链接"))
	}
	return nil
}

var windowsLabels = strings.NewReplacer("访达", "资源管理器", "废纸篓", "回收站")

func desktopLabel(label string) string {
	if runtime.GOOS != "windows" {
		return label
	}
	return windowsLabels.Replace(label)
}

func (a *App) openSystemFile(abs string) {
	if testing.Testing() {
		return
	}
	if runtime.GOOS == "windows" {
		switch strings.ToLower(filepath.Ext(abs)) {
		case ".exe", ".com", ".bat", ".cmd", ".msi", ".msp", ".scr", ".cpl", ".pif", ".lnk", ".url", ".reg", ".hta", ".ps1", ".vbs", ".vbe", ".js", ".jse", ".wsf", ".wsh", ".msc", ".appref-ms":
			a.flash("此项可能启动程序，请在资源管理器中查看")
			return
		}
	}
	log.Info("用系统默认应用打开", "path", abs)
	if err := mygo.Shell.OpenPath(abs); err != nil {
		log.Warn("系统默认应用打开失败", "path", abs, "err", err)
		a.flash("无法打开:" + err.Error())
	}
}

func (a *App) openPath(dir string) {
	if testing.Testing() {
		return
	}
	a.bg("打开数据目录", func() func() {
		defer diag.SpanSlow("app", "准备数据目录", 150*time.Millisecond)()
		err := os.MkdirAll(dir, 0o755)
		return func() {
			if err != nil {
				log.Warn("无法打开数据目录", "path", dir, "err", err)
				a.flash("无法打开:" + err.Error())
				return
			}
			log.Info("打开数据目录", "path", dir)
			if err := mygo.Shell.OpenPath(dir); err != nil {
				log.Warn("无法打开数据目录", "path", dir, "err", err)
				a.flash("无法打开:" + err.Error())
			}
		}
	})
}

func (a *App) revealInFinder(abs string) {
	if testing.Testing() || abs == "" {
		return
	}
	a.bg("在文件管理器中定位", func() func() {
		defer diag.SpanSlow("app", "检查定位文件", 150*time.Millisecond)()
		_, err := os.Stat(abs)
		return func() {
			if err != nil {
				log.Warn("无法定位文件", "path", abs, "err", err)
				a.flash("无法定位:" + err.Error())
				return
			}
			log.Info("在文件管理器中定位", "path", abs)
			mygo.Shell.ShowItemInFolder(abs)
		}
	})
}
