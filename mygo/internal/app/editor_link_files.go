package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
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
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return a.openPathRef(ref)
	}
	extension := strings.ToLower(filepath.Ext(abs))
	if isImageExt(extension) {
		a.openImageLightboxPath(abs)
		return true
	}
	if extension == ".html" || extension == ".htm" || extension == ".xhtml" || !isTextFile(abs) {
		a.openSystemFile(abs)
		return true
	}
	return a.openPathRef(ref)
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
	var buffer [8192]byte
	count, _ := file.Read(buffer[:])
	data := buffer[:count]
	if bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	if len(data) == len(buffer) {
		data = data[:len(data)-3]
	}
	return utf8.Valid(data)
}
