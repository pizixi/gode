package app

import (
	"crypto/rand"
	"errors"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"gode/internal/diag"
	"gode/internal/workspace"
)

const mdPasteImageMax = 10 << 20 // 10 MiB

// mdTryPasteImage 从剪贴板读图片,落盘并插入 Markdown(源码写语法,WYSIWYG 写图片语法进文档)。
// 返回 true 表示已处理,调用方不要再走默认粘贴。
func (a *App) mdTryPasteImage(c *ui.Context, tb *ideTab, md *mdState, segment *mdSeg) bool {
	source := a.mdSource(tb)
	var doc *richtext.Document
	if tb.diskRO || tb.st == nil || !source && (md == nil || !md.loaded || a.mdPreviewReadOnly(tb)) {
		return false
	}
	if !source {
		doc = md.doc
		if segment != nil {
			doc = segment.doc
		}
		if doc == nil {
			return false
		}
	}
	raw, ext, err := mdReadClipboardImage(c)
	if err != nil || len(raw) == 0 {
		return false
	}
	if len(raw) > mdPasteImageMax {
		a.toast = "剪贴板图片超过 10 MB,未粘贴"
		mdImgLog.Warn("粘贴图片过大", "bytes", len(raw))
		return true
	}
	project, buffer, version, filename := a.ide.fs, tb.buf, tb.buf.Version(), tb.path
	root, document := mdDocumentRoot(project, filename)
	dir := a.mdAssetDir()
	anchor, caret := 0, tb.st.Cursor()
	if doc != nil {
		anchor, caret = doc.Selection()
	}
	a.bg("保存 Markdown 粘贴图片", func() func() {
		defer diag.SpanSlow("edit.mdimg", "保存粘贴图片", 120*time.Millisecond)()
		rel, saveErr := saveMdClipboardImage(root, document, dir, raw, ext)
		return func() {
			if project != a.ide.fs || tb.buf != buffer || a.ide.tabOn(tb.id, a.ide.tabs) != tb && a.ide.tabOn(tb.id, a.ide.tabs2) != tb {
				return
			}
			if saveErr != nil {
				mdImgLog.Warn("保存粘贴图片失败", "err", saveErr)
				a.toast = "未能保存图片，请检查资源目录权限后重试"
				return
			}
			a.ide.dropLists()
			if tb.path != filename || buffer.Version() != version || a.mdSource(tb) != source || doc != nil && (tb.md != md || !md.loaded || a.mdPreviewReadOnly(tb)) {
				a.toast = "图片已保存为 " + rel + "；文档已变化，未插入引用"
				return
			}
			if doc == nil {
				tb.st.Select(caret, caret)
				a.insertMdImage(tb, rel, "")
			} else {
				doc.Edit(func(edit *richtext.Edit) { edit.Replace(anchor, caret, richtext.ParseMarkdown("![图片]("+rel+")")) })
				if segment != nil {
					a.mdWriteSegs(tb, md, segment)
				} else {
					a.mdWrite(tb, md)
				}
				md.loaded = false
			}
			a.toast = "已粘贴图片 " + rel
			mdImgLog.Info("已粘贴文档图片", "dest", rel)
		}
	})
	return true
}

func mdReadClipboardImage(c *ui.Context) (raw []byte, ext string, err error) {
	const jpegFmt = transfer.Format("image/jpeg")
	svc := c.Services().ReadClipboardData(transfer.PNG, jpegFmt)
	raw, err = svc.Read(transfer.PNG)
	ext = ".png"
	if err != nil || len(raw) == 0 {
		raw, err = svc.Read(jpegFmt)
		if err != nil || len(raw) == 0 {
			return nil, "", err
		}
		ext = ".jpg"
	}
	return raw, ext, nil
}

func saveMdClipboardImage(project workspace.FS, document, dir string, raw []byte, ext string) (string, error) {
	if workspace.ValidPath(dir) != nil || strings.ContainsAny(dir, "\\:") || project == nil {
		return "", errors.New("无效的图片资源目录")
	}
	destination := path.Join(dir, "paste-"+rand.Text()+ext)
	switch root := project.(type) {
	case *workspace.Mem:
		if err := root.Write(destination, string(raw)); err != nil {
			return "", err
		}
	case *workspace.OS:
		base, err := os.OpenRoot(root.Abs(""))
		if err != nil {
			return "", err
		}
		defer base.Close()
		if err = base.MkdirAll(filepath.FromSlash(dir), 0o755); err != nil {
			return "", err
		}
		name := filepath.FromSlash(destination)
		file, err := base.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return "", err
		}
		_, err = file.Write(raw)
		if err = errors.Join(err, file.Close()); err != nil {
			_ = base.Remove(name)
			return "", err
		}
	default:
		return "", errors.New("无法写入这个工作区")
	}
	rel, err := filepath.Rel(filepath.Dir(filepath.FromSlash(document)), filepath.FromSlash(destination))
	return (&url.URL{Path: filepath.ToSlash(rel)}).EscapedPath(), err
}
