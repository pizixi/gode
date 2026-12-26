package app

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestBlurWallpaper(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	src.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	before := bytes.Clone(src.Pix)
	if blurWallpaper(src, 0) != src {
		t.Fatal("关闭模糊应直接复用原图")
	}
	// 半径为 1，两轮横纵模糊，每一遍都复制边缘像素并四舍五入。
	got := blurWallpaper(src, 6)
	for i, v := range []byte{78, 47, 16, 63, 38, 12} {
		if c := got.RGBAAt(i%3, i/3); c != (color.RGBA{R: v, A: v}) {
			t.Fatalf("像素 %d 得到 %v，期望红色和透明度均为 %d", i, c, v)
		}
	}
	if !bytes.Equal(src.Pix, before) {
		t.Fatal("反复调整模糊需要保留原图")
	}
}
