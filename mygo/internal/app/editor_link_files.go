package app

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"gode/internal/diag"
)

func (a *App) openDirRef(ref string) bool {
	path, _, _ := splitPathRef(ref)
	abs, ok := a.resolveUserPath(path)
	if !ok {
		return false
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return false
	}
	var rel string
	var inside bool
	if a.multiRoot() {
		rel, inside = a.wsRelMulti(abs)
	} else {
		rel, inside = a.underProj(abs)
	}
	if !inside {
		a.revealInFinder(abs)
		return true
	}
	a.screen = ScreenWork
	a.nav, a.sideOpen = "files", true
	if rel != "" {
		parts := strings.Split(rel, "/")
		for index := range parts {
			a.ide.open[strings.Join(parts[:index+1], "/")] = true
		}
		a.ide.sel, a.ide.revealTo = rel, rel
	}
	log.Info("在文件树定位链接目录", "path", rel)
	return true
}

func (a *App) openPathSmart(ref string) bool {
	path, _, _ := splitPathRef(ref)
	path, _, _ = strings.Cut(path, "#")
	abs, ok := a.resolveUserPath(path)
	if !ok {
		return a.openPathRef(ref)
	}
	model, fs := a.ide, a.ide.fs
	a.bg("识别链接文件", func() func() {
		defer diag.SpanSlow("ide", "识别链接文件", 50*time.Millisecond)()
		info, err := os.Stat(abs)
		regular := err == nil && info.Mode().IsRegular()
		extension := strings.ToLower(filepath.Ext(abs))
		image := regular && isImageExt(extension)
		external := regular && !image && (extension == ".html" || extension == ".htm" || extension == ".xhtml" || !isTextFile(abs))
		return func() {
			if a.ide != model || model.fs != fs {
				return
			}
			switch {
			case image:
				a.openImageLightboxPath(abs)
			case external:
				a.openSystemFile(abs)
			default:
				if !a.openPathRef(ref) {
					a.flash("找不到 " + ref)
				}
			}
		}
	})
	return true
}

var binaryExts = map[string]bool{
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".ppt": true, ".pptx": true, ".key": true, ".pages": true, ".numbers": true,
	".zip": true, ".gz": true, ".tgz": true, ".tar": true, ".7z": true, ".rar": true, ".dmg": true, ".pkg": true, ".app": true,
	".mp4": true, ".mov": true, ".mkv": true, ".avi": true, ".mp3": true, ".wav": true, ".flac": true, ".m4a": true, ".aac": true,
	".psd": true, ".sketch": true, ".fig": true, ".ttf": true, ".otf": true, ".woff": true, ".woff2": true, ".sqlite": true, ".db": true,
}

func isTextFile(abs string) bool {
	if binaryExts[strings.ToLower(filepath.Ext(abs))] {
		return false
	}
	file, err := os.Open(abs)
	if err != nil {
		return true
	}
	defer file.Close()
	var buffer [zeroByteSample]byte
	count, _ := file.Read(buffer[:])
	sample := string(buffer[:count])
	if strings.IndexByte(sample, 0) >= 0 {
		name := bomEncoding(sample)
		return name == utf16LE || name == utf16BE || name == "" && guessUTF16(sample) != ""
	}
	for _, value := range buffer[:count] {
		if binaryControl(value) {
			return false
		}
	}
	return true
}
