package app

import (
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
	"gode/internal/workspace"
)

const (
	mdPictureEntries = 64
	mdPictureBytes   = 64 << 20
	mdPictureJobs    = 2
)

var errPictureBudget = errors.New("已达图片预览上限")

type mdImageContext struct {
	key      *byte
	cache    *mdPictureCache
	project  workspace.FS
	document string
	load     func(string) (ui.ImageSource, error)
}

type mdPictureKey struct {
	document    *byte
	src, backup string
}

func (ctx *mdImageContext) pictureKey(picture mdPicture, dark bool) mdPictureKey {
	key := mdPictureKey{document: ctx.key, src: picture.preferred(dark), backup: picture.src}
	if _, ok := mdImagePath(ctx.document, key.backup); !ok || key.src == key.backup {
		key.backup = ""
	}
	if _, ok := mdImagePath(ctx.document, key.src); !ok {
		key.src, key.backup = key.backup, ""
	}
	return key
}

type mdCachedPicture struct {
	source ui.ImageSource
	err    error
	used   time.Time
	bytes  int64
	ready  bool
}

type mdPictureCache struct {
	entries map[mdPictureKey]*mdCachedPicture
	bytes   int64
	jobs    int
}

func (ctx *mdImageContext) read(key mdPictureKey) (source ui.ImageSource, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			diag.Report("Markdown 图片解码", failure)
			source, err = nil, errors.New("图片解码失败")
		}
	}()
	source, err = ctx.load(key.src)
	if err != nil && key.backup != "" {
		return ctx.load(key.backup)
	}
	return source, err
}

// 每次排版的图片键只属于这一份预览，预览销毁后不会再命中。
func (ctx *mdImageContext) release() {
	if ctx == nil || ctx.cache == nil {
		return
	}
	for key := range ctx.cache.entries {
		if key.document == ctx.key {
			ctx.cache.remove(key)
		}
	}
}

func (cache *mdPictureCache) remove(key mdPictureKey) {
	if entry := cache.entries[key]; entry != nil {
		cache.bytes -= entry.bytes
		delete(cache.entries, key)
	}
}

func (cache *mdPictureCache) evict(now time.Time) bool {
	var oldest *mdCachedPicture
	var victim mdPictureKey
	for key, entry := range cache.entries {
		if entry.ready && now.Sub(entry.used) >= time.Second && (oldest == nil || entry.used.Before(oldest.used)) {
			victim, oldest = key, entry
		}
	}
	if oldest == nil {
		return false
	}
	cache.remove(victim)
	return true
}

func (a *App) mdPictureEntry(ctx *mdImageContext, key mdPictureKey, near bool, now time.Time) *mdCachedPicture {
	cache := &a.mdPictures
	if entry := cache.entries[key]; entry != nil {
		if near {
			entry.used = now
		}
		return entry
	}
	if !near || key.src == "" || cache.jobs >= mdPictureJobs {
		return nil
	}
	if len(cache.entries) >= mdPictureEntries && !cache.evict(now) {
		return &mdCachedPicture{ready: true, err: errPictureBudget}
	}
	if cache.entries == nil {
		cache.entries = make(map[mdPictureKey]*mdCachedPicture)
	}
	entry := &mdCachedPicture{used: now}
	ctx.cache = cache
	cache.entries[key] = entry
	cache.jobs++
	a.bg("加载 Markdown 图片", func() func() {
		source, err := ctx.read(key)
		return func() {
			cache.jobs--
			if cache.entries[key] != entry {
				return // 解码期间预览已关闭，不能重新占用缓存额度。
			}
			defer func() { entry.ready = true }()
			entry.err = err
			if err != nil {
				mdImgLog.Warn("无法预览文档图片", "err", err)
				return
			}
			width, height := ui.ImageSize(source)
			if width <= 0 || height <= 0 || width > 8192 || height > 8192 {
				entry.err = errors.New("图片尺寸不适合预览")
				return
			}
			size := int64(width*height) * 4
			if _, vector := source.(*ui.SVG); vector {
				size = max(size, 2<<20)
			}
			for cache.bytes+size > mdPictureBytes {
				if size > mdPictureBytes || !cache.evict(a.now()) {
					entry.err = errPictureBudget
					return
				}
			}
			entry.source, entry.bytes = source, size
			cache.bytes += size
		}
	})
	return entry
}

func mdPictureGroup(spans []parser.Inline) bool {
	count := 0
	for index := 0; index < len(spans); index = spans[index].Next {
		part := spans[index]
		switch part.Kind {
		case parser.SoftBreak, parser.LineBreak:
			continue
		case parser.HTML:
			if mdPictureBreak(part) {
				continue
			}
			return false
		case parser.Text:
			if strings.TrimSpace(part.Text) != "" {
				return false
			}
			continue
		case parser.Link:
			if mdLinkedImage(spans, index) < 0 {
				return false
			}
		case parser.Image:
		default:
			return false
		}
		count++
		if count > 128 {
			return false
		}
	}
	return count > 0
}

func mdPictureBreak(span parser.Inline) bool {
	if span.Kind != parser.HTML {
		return span.Kind == parser.LineBreak
	}
	return strings.EqualFold(strings.TrimRight(strings.TrimSpace(strings.TrimSuffix(span.Text, ">")), " /\t"), "<br")
}

func mdLinkedImage(spans []parser.Inline, link int) int {
	image := -1
	for index := link + 1; index < spans[link].Next; index = spans[index].Next {
		part := spans[index]
		switch {
		case part.Kind == parser.Image && image < 0:
			image = index
		case part.Kind == parser.SoftBreak || part.Kind == parser.LineBreak || part.Kind == parser.Text && strings.TrimSpace(part.Text) == "":
		default:
			return -1
		}
	}
	return image
}

type mdRowImage struct {
	picture mdPicture
	key     mdPictureKey
	newLine bool
}

func mdRowImages(spans []parser.Inline, layout *mdHTMLLayout, ctx *mdImageContext, dark bool) []mdRowImage {
	var items []mdRowImage
	newLine := false
	for index := 0; index < len(spans); index = spans[index].Next {
		part := spans[index]
		link, image := "", index
		if part.Kind == parser.Link {
			link, image = part.Dest, mdLinkedImage(spans, index)
		} else if part.Kind != parser.Image {
			newLine = newLine || mdPictureBreak(part)
			continue
		}
		var picture mdPicture
		if layout != nil {
			picture = layout.pictures[spans[image].Start]
		}
		if picture.src == "" {
			picture = mdPicture{src: spans[image].Dest, title: spans[image].Title, alt: parser.PlainText(spans[image+1 : spans[image].Next])}
		}
		picture.link = link
		items = append(items, mdRowImage{picture: picture, key: ctx.pictureKey(picture, dark), newLine: newLine && len(items) > 0})
		newLine = false
	}
	return items
}

func (a *App) mdPictureRow(c *ui.Context, md *mdState, doc *parser.Document, index int, layout *mdHTMLLayout, options *markdown.Options) bool {
	block := doc.Block(index)
	if block.Kind != parser.Paragraph {
		return false
	}
	spans := doc.Inlines(index)
	if !mdPictureGroup(spans) {
		return false
	}
	row := ui.Row(c).FillWidth().MinWidth(0).Wrap().Gap(5).AlignItems(ui.Center)
	if layout != nil {
		row.Justify(mdTextAlign(layout.alignAt(block.Start)))
	}
	type imageRow struct {
		doc      *parser.Document
		revision uint32
		ctx      *mdImageContext
		dark     bool
		images   []mdRowImage
	}
	state := ui.Local(row, "images", func() imageRow { return imageRow{} })
	if dark := a.tk.Dark(); state.doc != doc || state.revision != block.Revision() || state.ctx != md.images || state.dark != dark {
		*state = imageRow{doc: doc, revision: block.Revision(), ctx: md.images, dark: dark, images: mdRowImages(spans, layout, md.images, dark)}
	}
	near, now := row.InViewMargin(160), a.now()
	wait := md.pictureReady.Sub(now)
	if wait > 0 {
		c.After(wait)
	}
	row.Children(func() {
		for index, item := range state.images {
			if item.newLine {
				ui.Box(c).FillWidth().Height(0).Shrink(0)
			}
			var entry *mdCachedPicture
			if wait <= 0 {
				entry = a.mdPictureEntry(md.images, item.key, near, now)
			}
			a.mdShowPicture(c.Key(index), item, entry, options)
		}
	})
	return true
}

func mdPictureWidth(picture mdPicture, naturalWidth, naturalHeight float32) float32 {
	width := naturalWidth
	if picture.width > 0 {
		width = float32(picture.width)
	}
	if picture.height > 0 && naturalHeight > 0 {
		fromHeight := float32(picture.height) * naturalWidth / naturalHeight
		if picture.width == 0 || fromHeight < width {
			width = fromHeight
		}
	}
	return width
}

func (a *App) mdShowPicture(c *ui.Context, item mdRowImage, entry *mdCachedPicture, options *markdown.Options) {
	picture := item.picture
	label := strings.TrimSpace(picture.alt)
	if label == "" {
		label = "图片"
	}
	var box ui.Element
	if picture.link != "" {
		box = ui.ButtonBase(c).Role(ui.RoleLink).Cursor(ui.CursorPointer).TextColor(a.tk.AcTx)
		box.OnClick(func() { options.OnLink(picture.link) })
		kit.CtxMenu(box, func(menu *ui.Menu) { options.LinkMenu(menu, picture.link) })
	} else {
		box = ui.Row(c).Role(ui.RoleImage).TextColor(a.tk.Tx2)
	}
	box.Label(label).MinWidth(0).MaxWidthPercent(100)
	if entry != nil && entry.source != nil {
		width, height := ui.ImageSize(entry.source)
		if picture.percent > 0 {
			box.WidthPercent(float32(picture.percent))
			if picture.height > 0 {
				box.MaxWidth(float32(picture.height) * width / height)
			}
		} else {
			box.Width(mdPictureWidth(picture, width, height))
		}
		box.AspectRatio(width / height).Tooltip(picture.title).Children(func() {
			ui.Image(c, entry.source).Fill().Label(label)
		})
		return
	}
	status := "正在载入图片…"
	switch {
	case item.key.src == "":
		status = "仅预览工作区内的相对图片"
	case entry != nil && entry.err != nil:
		status = entry.err.Error()
	default:
		label += " · " + status
	}
	if picture.link != "" {
		status += " · 打开链接"
	}
	box.Padding(3, 8).Background(a.tk.Fill1).Border(1, a.tk.Bd1).Radius(a.tk.RSm()).Tooltip(status).Children(func() {
		ui.Text(c, label).MinWidth(0).FontSize(theme.FsCap)
	})
	if entry != nil && entry.err != nil {
		kit.Btn(c, "重试", kit.BtnOpt{Small: true, Tip: status}).OnClick(func() {
			mdImgLog.Info("重试文档图片")
			a.mdPictures.remove(item.key)
		})
	}
}
