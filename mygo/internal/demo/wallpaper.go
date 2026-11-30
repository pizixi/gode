package demo

import (
	"image"
	"math"
)

const WallpaperSample = "@sample"

// Wallpaper 使用与设计稿示例相同的色调，不依赖网络或本机文件。
func Wallpaper() *image.RGBA {
	const width, height = 1280, 800
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	start, end := [3]float64{50, 66, 114}, [3]float64{129, 109, 143}
	teal, sand := [3]float64{71, 137, 150}, [3]float64{239, 199, 160}
	for row := range height {
		yPos := float64(row) / (height - 1)
		for column := range width {
			xPos := float64(column) / (width - 1)
			base := .3*xPos + .7*yPos
			cool := max(0, 1-math.Hypot((xPos-.72)/.57, (yPos-.45)/.76))
			warm := max(0, 1-math.Hypot((xPos-.24)/.58, (yPos-1)/.84))
			pixel := row*picture.Stride + column*4
			for channel := range 3 {
				tone := start[channel]*(1-base) + end[channel]*base
				tone = tone*(1-cool) + teal[channel]*cool
				picture.Pix[pixel+channel] = byte(tone*(1-warm) + sand[channel]*warm + .5)
			}
			picture.Pix[pixel+3] = 255
		}
	}
	return picture
}

func WallpaperScenario(state string) (path string, loading bool) {
	switch state {
	case "empty", "reduced", "save-error", "save-loading":
		return "", false
	case "loading":
		return "风景.jpg", true
	case "error":
		return "风景.jpg", false
	case "file-limit", "pixel-limit":
		return "风景.png", false
	default:
		return WallpaperSample, false
	}
}
