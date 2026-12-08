package app

import (
	"crypto/sha256"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
)

type wallpaperCache struct {
	name          string
	write, reload bool
}

func wallpaperCacheKey(path string, info os.FileInfo) [sha256.Size]byte {
	return sha256.Sum256(fmt.Appendf(nil, "%q:%d:%d", path, info.Size(), info.ModTime().UnixNano()))
}

func (cache wallpaperCache) read(key [sha256.Size]byte, bounds image.Rectangle) *image.RGBA {
	if cache.reload {
		return nil
	}
	file, err := os.Open(cache.name)
	if err != nil {
		return nil
	}
	defer file.Close()
	var source, checksum [sha256.Size]byte
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(source)+len(checksum)+4*bounds.Dx()*bounds.Dy()) {
		return nil
	}
	if _, err := io.ReadFull(file, source[:]); err != nil || source != key {
		return nil
	}
	if _, err := io.ReadFull(file, checksum[:]); err != nil {
		return nil
	}
	texture := image.NewRGBA(bounds)
	if _, err := io.ReadFull(file, texture.Pix); err != nil || sha256.Sum256(texture.Pix) != checksum {
		return nil
	}
	appearanceLog.Debug("复用壁纸纹理缓存")
	return texture
}

func (cache wallpaperCache) store(key [sha256.Size]byte, texture *image.RGBA) error {
	dir := filepath.Dir(cache.name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "wallpaper-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	checksum := sha256.Sum256(texture.Pix)
	for _, data := range [][]byte{key[:], checksum[:], texture.Pix} {
		if _, err = file.Write(data); err != nil {
			_ = file.Close()
			return err
		}
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), cache.name)
}

func (cache wallpaperCache) discard() {
	if !cache.write {
		return
	}
	if err := os.Remove(cache.name); err != nil && !os.IsNotExist(err) {
		appearanceLog.Warn("无法清理壁纸纹理缓存", "err", err)
	}
}
