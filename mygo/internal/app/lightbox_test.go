package app

import (
	"os"
	"path/filepath"
	"testing"

	"gode/internal/kit"
)

func TestLightboxReloadsCurrentImage(t *testing.T) {
	defer kit.SetMotion(kit.MotionOn())
	kit.SetMotion(false)
	path := filepath.Join(t.TempDir(), "图.svg")
	write := func(width string) {
		t.Helper()
		doc := `<svg xmlns="http://www.w3.org/2000/svg" width="` + width + `" height="8"><rect width="8" height="8"/></svg>`
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{}
	write("12")
	a.openLightbox([]string{path, path + ".missing"}, nil, 0)
	if a.lb.src == nil || a.lb.natW != 12 {
		t.Fatal("未载入第一张图片")
	}
	a.lbStep(1)
	if a.lb.src != nil || !a.lb.miss {
		t.Fatal("切到缺失图片时应释放上一张图")
	}
	a.closeLightbox()
	if a.lb != nil {
		t.Fatal("关闭后仍保留灯箱")
	}
	write("24")
	a.openImageLightboxPath(path)
	if a.lb.src == nil || a.lb.natW != 24 {
		t.Fatal("重新打开同一路径应读取更新后的图片")
	}
}

func TestLightboxFitScale(t *testing.T) {
	k := lightboxFitScale(2000, 1000, 800, 600)
	if k > 1 || k <= 0 {
		t.Fatalf("适应系数应在 (0,1],得 %v", k)
	}
	w, h := lightboxDisplaySize(1000, 800, 800, 600, 1)
	if w > 800*lbFitW+1 || h > 600*lbFitH+1 {
		t.Fatalf("适应尺寸不应超过上限: %v×%v", w, h)
	}
	pct := lightboxZoomPct(1000, 800, 800, 600, 2)
	if pct < 100 {
		t.Fatalf("2× 缩放百分比应 ≥100,得 %d", pct)
	}
}
