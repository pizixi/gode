package app

import (
	"bytes"
	"errors"
	"image"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/workspace"
)

func mdImagePath(document, reference string) (string, bool) {
	address, err := url.Parse(reference)
	if err != nil || address.Scheme != "" || address.Host != "" || address.Path == "" || path.IsAbs(address.Path) || strings.ContainsAny(address.Path, "\\:\x00") {
		return "", false
	}
	rel := path.Join(path.Dir(document), address.Path)
	return rel, rel != "." && fs.ValidPath(rel) && filepath.IsLocal(filepath.FromSlash(rel))
}

func mdDocumentRoot(project workspace.FS, document string) (workspace.FS, string) {
	root := workspace.Unwrap(project)
	if workspace.IsExternalPath(document) {
		root, document = workspace.NewOS(filepath.Dir(document)), filepath.Base(document)
	} else if multi, ok := root.(*workspace.Multi); ok {
		index, rel, found := multi.Split(document)
		if !found {
			return nil, ""
		}
		root, document = workspace.Unwrap(multi.Roots()[index].FS), rel
	}
	return root, document
}

func mdDocumentImages(project workspace.FS, document string) func(string) (ui.ImageSource, error) {
	root, document := mdDocumentRoot(project, document)
	return func(reference string) (ui.ImageSource, error) {
		defer diag.SpanSlow("markdown", "读取文档图片", 120*time.Millisecond)()
		rel, ok := mdImagePath(document, reference)
		if !ok || root == nil {
			return nil, errors.New("只预览项目内的相对图片")
		}
		limit := 8 << 20
		vector := strings.EqualFold(path.Ext(rel), ".svg")
		if vector {
			limit = 2 << 20
		}
		var data []byte
		if disk, ok := root.(*workspace.OS); ok {
			base, err := os.OpenRoot(disk.Abs(""))
			if err != nil {
				return nil, err
			}
			defer base.Close()
			name := filepath.FromSlash(rel)
			info, err := base.Stat(name)
			if err != nil {
				return nil, err
			}
			if !info.Mode().IsRegular() || info.Size() > int64(limit) {
				return nil, errors.New("图片不是普通文件或超过预览上限")
			}
			file, err := base.Open(name)
			if err != nil {
				return nil, err
			}
			defer file.Close()
			data, err = io.ReadAll(io.LimitReader(file, int64(limit)+1))
			if err != nil || len(data) > limit {
				return nil, errors.New("图片读取失败或超过预览上限")
			}
		} else {
			text, err := workspace.ReadLimit(root, rel, limit)
			if err != nil {
				return nil, err
			}
			data = []byte(text)
		}
		if vector {
			picture, err := ui.ParseSVG(data)
			if err != nil {
				return nil, err
			}
			width, height := picture.Size()
			if !(width > 0 && height > 0 && width <= 8192 && height <= 8192 && width*height <= 16<<20) {
				return nil, errors.New("图片尺寸超过预览上限")
			}
			return picture, nil
		}
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if config.Width <= 0 || config.Height <= 0 || config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 16<<20 {
			return nil, errors.New("图片尺寸超过预览上限")
		}
		return ui.DecodeBitmapScaled(data, 4096)
	}
}
