package app

import (
	"bufio"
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

func loadWallpaper(path string) (*image.RGBA, error) {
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
	picture, _, err := image.Decode(reader())
	if err != nil {
		return nil, err
	}
	bounds := picture.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if !validWallpaperSize(width, height, picture.ColorModel()) {
		return nil, fmt.Errorf("%w：%d×%d", errWallpaperDimensions, width, height)
	}
	if side := max(width, height); side > wallpaperTexture {
		width, height = max(1, width*wallpaperTexture/side), max(1, height*wallpaperTexture/side)
	}
	texture := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(texture, texture.Bounds(), picture, bounds, draw.Src, nil)
	return texture, nil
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
	if strength == 0 {
		return source
	}
	width, height := source.Bounds().Dx(), source.Bounds().Dy()
	radius := max(1, (strength*min(width, height)+400)/800)
	scratch, result := image.NewRGBA(source.Bounds()), image.NewRGBA(source.Bounds())
	blurWallpaperAxis(scratch.Pix, source.Pix, height, width, source.Stride, 4, radius)
	blurWallpaperAxis(result.Pix, scratch.Pix, width, height, 4, source.Stride, radius)
	blurWallpaperAxis(scratch.Pix, result.Pix, height, width, source.Stride, 4, radius)
	blurWallpaperAxis(result.Pix, scratch.Pix, width, height, 4, source.Stride, radius)
	return result
}

func blurWallpaperAxis(dst, src []byte, lines, length, lineStride, step, radius int) {
	samples := radius*2 + 1
	for line := range lines {
		start := line * lineStride
		var sum [4]int
		for offset := -radius; offset <= radius; offset++ {
			pixel := start + min(max(offset, 0), length-1)*step
			for channel := range sum {
				sum[channel] += int(src[pixel+channel])
			}
		}
		for index := range length {
			pixel := start + index*step
			enter := start + min(index+radius+1, length-1)*step
			leave := start + max(index-radius, 0)*step
			for channel := range sum {
				dst[pixel+channel] = byte((sum[channel] + samples/2) / samples)
				sum[channel] += int(src[enter+channel]) - int(src[leave+channel])
			}
		}
	}
}
