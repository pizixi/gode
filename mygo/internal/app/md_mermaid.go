package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/mermaid"
	"gode/internal/theme"
)

const mmCacheMax = 64

type mmCached struct {
	scene mermaid.Scene
	err   error
	ready bool
}

type mmViewer struct {
	open  bool
	title string
	src   string
	scale float32
	panX  float32
	panY  float32
	fit   bool

	at, closeAt time.Time // 入场 / 退场动画起点(与图片灯箱同一套:遮罩淡入、内容轻微放大到位)
	drag        *lbDrag   // 拖动累计(区分「点一下」与「拖动」:拖动结束不算点击)
	aw, ah      float32   // 画布区域上一帧的宽高(按钮缩放要以区域中心为中心)
}

func mmKey(src string) string {
	h := sha256.Sum256([]byte(src))
	return hex.EncodeToString(h[:16])
}

func (a *App) mmCacheInit() {
	if a.mmCache == nil {
		a.mmCache = map[string]*mmCached{}
	}
}

func (a *App) mmEnsure(src string) *mmCached {
	a.mmCacheInit()
	k := mmKey(src)
	if e, ok := a.mmCache[k]; ok {
		return e
	}
	if len(a.mmCache) >= mmCacheMax {
		a.mmCache = map[string]*mmCached{}
	}
	e := &mmCached{}
	a.mmCache[k] = e
	body := src
	a.bg("mermaid-render", func() func() {
		defer diag.SpanSlow("mermaid", "排版图表", 80*time.Millisecond)()
		sc, err := mermaid.Render(body)
		return func() {
			e.scene = sc
			if err != nil {
				e.err = err
			}
			e.ready = true
		}
	})
	return e
}

func (a *App) mmCardTitle(src string) string {
	if k, ok := mermaid.KindTitle(src); ok {
		return "Mermaid · " + k
	}
	return "Mermaid"
}

func (a *App) foldMermaidBlock(c *ui.Context, b *markdown.CodeBlockView, edit ...func()) {
	src := strings.TrimRight(b.Code(), "\n")
	t := a.tk
	tile := a.mmCardTitle(src)
	entry := a.mmEnsure(src)
	card := a.box(c).Background(t.Sunken).Radius(t.RMd()).Border(1, t.Bd1).Clip()
	showSrc := ui.Local(card, "mermaid-source", func() bool { return false })
	card.Children(func() {
		ui.Row(c).Height(theme.Px(28)).PaddingX(8).Gap(6).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(t.Bd1).Children(func() {
			kit.Ic(c, "layers", kit.S12).TextColor(t.Tx3)
			ui.Text(c, tile).FontSize(theme.FsCap).TextColor(t.Tx3)
			ui.Text(c, mmHeadline(src)).Grow(1).SingleLine().FontSize(theme.FsCap).TextColor(t.Tx2)
			kit.Ib(c, "copy", kit.IbOpt{Small: true, Tip: "复制源码"}).OnClick(func() { a.copyOut(src, "Mermaid 源码") })
			if entry.ready && entry.err == nil {
				kit.Ib(c, "max", kit.IbOpt{Small: true, Tip: "全屏查看"}).OnClick(func() {
					a.openMmViewer(tile, src)
				})
			}
			if len(edit) > 0 && edit[0] != nil {
				kit.Btn(c, "编辑", kit.BtnOpt{Small: true, Variant: kit.BtnGhost, Tip: "在预览中编辑此图表"}).OnClick(edit[0])
			}
			kit.Btn(c, map[bool]string{true: "查看图", false: "查看源码"}[*showSrc], kit.BtnOpt{Small: true, Variant: kit.BtnGhost}).OnClick(func() {
				*showSrc = !*showSrc
			})
		})
		if *showSrc || (entry.ready && entry.err != nil) {
			a.mmSourceBody(c, src, entry.err)
		} else if !entry.ready {
			ui.Column(c).Height(120).Padding(12).Gap(8).Children(func() {
				kit.SkelRows(c, 3)
				ui.Text(c, "正在排版…").FontSize(theme.FsCap).TextColor(t.Tx3)
			})
		} else {
			a.mmSceneCard(c, &entry.scene, tile, src)
		}
	})
}

func mmHeadline(src string) string {
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "%%") || line == "---" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "title ") {
			return strings.TrimSpace(line[6:])
		}
		parts := strings.Fields(line)
		if len(parts) >= 2 {
			return strings.Join(parts[1:], " ")
		}
		break
	}
	return "图表"
}

func (a *App) mmSourceBody(c *ui.Context, src string, err error) {
	t := a.tk
	ui.Column(c).Padding(8).Gap(6).Children(func() {
		if err != nil {
			msg := err.Error()
			if re, ok := err.(mermaid.RenderError); ok {
				msg = re.Error()
			}
			ui.Text(c, msg+",以下为源码").FontSize(theme.FsCap).TextColor(t.Warn)
		}
		key := foldKey("cb-mm-src", mmKey(src))
		a.foldBody(c, key, src, false, true, func() { a.copyOut(src, "Mermaid 源码") })
	})
}

func (a *App) mmSceneCard(c *ui.Context, sc *mermaid.Scene, title, src string) {
	if sc == nil || sc.Width <= 0 || sc.Height <= 0 {
		return
	}
	const maxH = float32(480)
	const pad = float32(8)
	// 按卡片宽度适应(只缩小不放大):此前固定 1:1 画,宽图被右边裁掉、左边留一大片空白
	box := ui.Box(c).Clip().Cursor(ui.CursorPointer)
	bw := box.Bounds().W
	scale := float32(1)
	if bw > 0 {
		scale = min(1, (bw-pad*2)/sc.Width)
	}
	scale = max(scale, 0.2)
	w, h := a.mmSceneSize(sc, scale)
	left := pad
	if bw > w+pad*2 {
		left = (bw - w) / 2 // 窄图居中
	}
	box.Height(min(h+pad*2, maxH)).Tooltip("点击全屏查看")
	box.OnClick(func() { a.openMmViewer(title, src) })
	box.Children(func() {
		// 绘制层必须有明确尺寸:文字层是绝对定位,撑不开高度,否则整张图高度为 0 看不见
		layer := ui.Box(c).Size(w, h).Margin(pad, 0, 0, left)
		layer.Draw(func(p *ui.Painter, r ui.Rect) {
			a.paintMmScene(p, sc, scale, r.X, r.Y)
		})
		layer.Children(func() {
			a.mmTextLayer(c, sc, scale)
		})
	})
}

func (a *App) paintMmScene(p *ui.Painter, sc *mermaid.Scene, scale float32, ox, oy float32) {
	pt := func(x, y float32) (float32, float32) { return ox + x*scale, oy + y*scale }
	for _, it := range sc.Items {
		switch {
		case it.Rect != nil:
			r := it.Rect
			x, y := pt(r.X, r.Y)
			rr := ui.Rect{X: x, Y: y, W: r.W * scale, H: r.H * scale}
			fill := a.mmColor(r.Fill, true)
			if fill.A > 0 {
				p.Fill(rr, fill, r.R*scale)
			}
			if r.Stroke != nil {
				p.Stroke(rr, a.mmColor(r.Stroke, false), r.R*scale, r.Width*scale)
			}
		case it.Poly != nil:
			poly := it.Poly
			if len(poly.Pts) < 2 {
				continue
			}
			path := &ui.Path{}
			path.MoveTo(pt(poly.Pts[0][0], poly.Pts[0][1]))
			for _, q := range poly.Pts[1:] {
				path.LineTo(pt(q[0], q[1]))
			}
			if poly.Closed {
				path.Close()
				if poly.Fill != nil {
					p.FillPath(path, a.mmColor(poly.Fill, true))
				}
			}
			if poly.Stroke != nil {
				p.StrokePath(path, poly.Width*scale, a.mmColor(poly.Stroke, false))
			}
		}
	}
}

func (a *App) mmTextLayer(c *ui.Context, sc *mermaid.Scene, scale float32) {
	for i, it := range sc.Items {
		if it.Text == nil {
			continue
		}
		t := it.Text
		col := a.mmColor(&t.Paint, false)
		row := ui.Row(c.Key("mmt-" + itoa(i))).Absolute().
			Top(t.Y*scale - t.Size*scale*0.65).
			FontSize(t.Size * scale).
			TextColor(col).
			MinWidth(t.Size * scale * 8)
		switch t.Anchor {
		case mermaid.AnchorMiddle:
			row.Left(t.X*scale - 200*scale).Width(400 * scale).Justify(ui.Center)
		case mermaid.AnchorEnd:
			row.Left(t.X*scale - 400*scale).Width(400 * scale).Justify(ui.End)
		default:
			row.Left(t.X * scale)
		}
		if t.Bold {
			row.FontWeight(500)
		}
		row.Children(func() { ui.Text(c, t.Text).SingleLine() })
	}
}

func (a *App) mmColor(p *mermaid.Paint, fill bool) ui.Color {
	if p == nil {
		return ui.Transparent
	}
	t := a.tk
	if rgb, ok := p.RGB(); ok {
		return ui.RGBA(byte((rgb>>16)&0xff), byte((rgb>>8)&0xff), byte(rgb&0xff), 255)
	}
	if acc, ok := p.Accent(); ok {
		cols := []ui.Color{t.Ac, t.Info, t.Ok, t.Warn, t.Err, t.Vio, t.Cyan, t.Pink}
		return cols[acc%uint8(len(cols))]
	}
	if role, ok := p.Role(); ok {
		switch role {
		case mermaid.RoleSurface:
			return t.BG
		case mermaid.RoleNode:
			return t.Raised
		case mermaid.RoleBorder:
			return t.Bd3
		case mermaid.RoleLine:
			return t.Tx3
		case mermaid.RoleText:
			return t.Tx1
		case mermaid.RoleMuted:
			return t.Tx3
		case mermaid.RoleNote:
			return t.WarnSoft
		case mermaid.RoleGroup:
			return t.Fill2
		default:
			if fill {
				return t.Raised
			}
			return t.Tx3
		}
	}
	if fill {
		return t.Raised
	}
	return t.Tx1
}

func (a *App) openMmViewer(title, src string) {
	a.mmView = mmViewer{open: true, title: title, src: src, scale: 1, fit: true, at: kit.Now()}
	a.frameSoon()
	diag.L("app").Info("打开 Mermaid 全屏", "title", title)
}

func isMermaidInfo(info string) bool {
	// 没写语言的围栏(``` 后面直接换行)info 为空,不能直接取第一个词,否则越界 panic
	f := strings.Fields(strings.TrimSpace(info))
	return len(f) > 0 && strings.ToLower(f[0]) == "mermaid"
}

func (a *App) mmSceneSize(sc *mermaid.Scene, scale float32) (float32, float32) {
	if sc == nil {
		return 0, 0
	}
	return sc.Width * scale, sc.Height * scale
}

func fmtMmPct(s float32) string {
	return fmt.Sprintf("%.0f%%", s*100)
}
