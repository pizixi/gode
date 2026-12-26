package app

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"

	"gode/internal/demo"
	"golang.org/x/image/draw"
)

const (
	maxWallpaperMiB         = 192
	maxWallpaperPixels      = 64_000_000
	maxWallpaperSide        = 32_768
	maxWallpaperDecodeBytes = 320 << 20
	wallpaperTexture        = 1920
)

var (
	errWallpaperFileSize   = errors.New("图片文件超过 192 MiB")
	errWallpaperDimensions = errors.New("图片分辨率超出解码安全上限")
)

type wallpaperReader struct {
	*bufio.Reader
	io.ReaderAt
}

func loadWallpaper(path string, cache wallpaperCache) (*image.RGBA, error) {
	keptCache := false
	defer func() {
		if !keptCache {
			cache.discard()
		}
	}()
	if path == demo.WallpaperSample {
		return demo.Wallpaper(), nil
	}
	if !filepath.IsAbs(path) {
		return nil, errors.New("需要图片的绝对路径")
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("所选路径不是普通文件")
	}
	if info.Size() > maxWallpaperMiB<<20 {
		return nil, fmt.Errorf("%w：%d 字节", errWallpaperFileSize, info.Size())
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader := func() wallpaperReader {
		section := io.NewSectionReader(file, 0, info.Size())
		return wallpaperReader{Reader: bufio.NewReader(section), ReaderAt: section}
	}
	config, _, err := image.DecodeConfig(reader())
	if err != nil {
		return nil, err
	}
	if !validWallpaperSize(config.Width, config.Height, config.ColorModel) {
		return nil, fmt.Errorf("%w：%d×%d", errWallpaperDimensions, config.Width, config.Height)
	}
	cachedBounds := wallpaperBounds(config.Width, config.Height)
	useCache := cache.name != "" && max(config.Width, config.Height) > wallpaperTexture
	var key [sha256.Size]byte
	if useCache {
		key = wallpaperCacheKey(path, info)
		if texture := cache.read(key, cachedBounds); texture != nil {
			keptCache = true
			return texture, nil
		}
	}
	picture, _, err := image.Decode(reader())
	if err != nil {
		return nil, err
	}
	bounds := picture.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if !validWallpaperSize(width, height, picture.ColorModel()) {
		return nil, fmt.Errorf("%w：%d×%d", errWallpaperDimensions, width, height)
	}
	texture := image.NewRGBA(wallpaperBounds(width, height))
	draw.ApproxBiLinear.Scale(texture, texture.Bounds(), picture, bounds, draw.Src, nil)
	if useCache && cache.write && texture.Bounds() == cachedBounds {
		if current, err := file.Stat(); err == nil && wallpaperCacheKey(path, current) == key {
			if err := cache.store(key, texture); err != nil {
				appearanceLog.Warn("无法保存壁纸纹理缓存", "err", err)
			} else {
				keptCache = true
			}
		}
	}
	return texture, nil
}

func wallpaperBounds(width, height int) image.Rectangle {
	if side := max(width, height); side > wallpaperTexture {
		width, height = max(1, width*wallpaperTexture/side), max(1, height*wallpaperTexture/side)
	}
	return image.Rect(0, 0, width, height)
}

func validWallpaperSize(width, height int, model color.Model) bool {
	bytesPerPixel := 4
	if model == color.RGBA64Model || model == color.NRGBA64Model {
		bytesPerPixel = 8
	}
	pixelBudget := min(maxWallpaperPixels, maxWallpaperDecodeBytes/bytesPerPixel)
	return width > 0 && height > 0 && max(width, height) <= maxWallpaperSide && width <= pixelBudget/height
}

// blurWallpaper 仅处理纹理，保留原图供滑块反复调整。双向两轮盒式卷积近似高斯模糊。
func blurWallpaper(source *image.RGBA, strength int) *image.RGBA {
	if strength == 0 || source.Rect.Empty() {
		return source
	}
	width, height := source.Bounds().Dx(), source.Bounds().Dy()
	radius := max(1, (strength*min(width, height)+400)/800)
	// 同一半径下通道和的取值有限，预先算好四舍五入的平均值。
	samples := radius*2 + 1
	average := make([]byte, samples*255+1)
	for sum := range average {
		average[sum] = byte((sum + samples/2) / samples)
	}
	result := image.NewRGBA(source.Bounds())
	draw.Draw(result, result.Bounds(), source, source.Rect.Min, draw.Src)
	line := make([][4]byte, max(width, height))
	for range 2 {
		blurWallpaperAxis(result.Pix, line[:width], height, result.Stride, 4, radius, average)
		blurWallpaperAxis(result.Pix, line[:height], width, 4, result.Stride, radius, average)
	}
	return result
}

func blurWallpaperAxis(pixels []byte, line [][4]byte, lines, lineStride, step, radius int, average []byte) {
	for n := range lines {
		start := n * lineStride
		// 保存当前行或列后就能原地写回，无需另一张同尺寸纹理。
		for i := range line {
			line[i] = [4]byte(pixels[start+i*step:])
		}
		var sum [4]int
		for offset := -radius; offset <= radius; offset++ {
			pixel := line[min(max(offset, 0), len(line)-1)]
			for channel := range sum {
				sum[channel] += int(pixel[channel])
			}
		}
		for i := range line {
			enter := line[min(i+radius+1, len(line)-1)]
			leave := line[max(i-radius, 0)]
			offset := start + i*step
			dst := pixels[offset : offset+4]
			for channel := range sum {
				dst[channel] = average[sum[channel]]
				sum[channel] += int(enter[channel]) - int(leave[channel])
			}
		}
	}
}
