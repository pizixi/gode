package app

import (
	"context"
	"io"
	"os"
	"strings"
	"time"

	"gode/internal/diag"
	"gode/internal/workspace"
)

type fileListScan struct {
	cancel  context.CancelFunc
	ignored bool
}

const paletteScanningHint = "正在查找文件…"

func (a *App) paletteFiles() []string {
	d := a.ide
	if a.pq.demoScanning {
		return nil
	}
	includeIgnored := a.pq.includeIgnored
	if d.filesScan != nil {
		if d.filesScan.ignored == includeIgnored {
			return nil
		}
		d.filesScan.cancel()
		d.filesScan = nil
	}
	if d.pickerCatalog.files != nil && d.pickerCatalog.ignored == includeIgnored {
		return d.pickerCatalog.files
	}
	roots := a.searchRoots()
	if a.win == nil {
		files, capped := collectSearchCatalog(context.Background(), d.fs, projectFileLimit, includeIgnored, roots, nil)
		d.pickerCatalog = searchCatalog{files: files, capped: capped, ignored: includeIgnored}
		d.filesEpoch++
		return files
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &fileListScan{cancel: cancel, ignored: includeIgnored}
	d.filesScan = job
	fs := d.fs
	a.bg("查找项目文件", func() func() {
		defer diag.SpanSlow("ide", "后台枚举项目文件", 100*time.Millisecond)()
		files, truncated := collectSearchCatalog(ctx, fs, projectFileLimit, includeIgnored, roots, nil)
		return func() {
			cancel()
			if d.filesScan == job {
				d.filesScan = nil
				d.pickerCatalog = searchCatalog{files: files, capped: truncated, ignored: includeIgnored}
				d.filesEpoch++
			}
		}
	})
	return nil
}

func (a *App) rankedPaletteFiles(q string) []scored {
	paths := a.paletteFiles()
	pq := &a.pq
	if paths == nil {
		if pq.demoScanning || a.ide.filesScan != nil {
			pq.fileHint = paletteScanningHint
		}
		return nil
	}
	if a.ide.pickerCatalog.capped {
		pq.fileHint = "文件范围已达上限"
	}
	if pq.rankQ == q && pq.rankEpoch == a.ide.filesEpoch {
		return pq.ranked
	}
	pq.rankQ, pq.rankEpoch = q, a.ide.filesEpoch
	type candidate struct {
		path  string
		score int
	}
	var best [20]candidate
	count := 0
	query := []rune(strings.ToLower(q))
	for _, path := range paths {
		score := fuzzyScore(query, path)
		if score < 0 {
			continue
		}
		base := path[strings.LastIndexByte(path, '/')+1:]
		if strings.EqualFold(q, path) {
			score += 1000
		} else if strings.EqualFold(q, base) {
			score += 500
		} else if fuzzyScore(query, base) >= 0 {
			score += 20
		}
		if count < len(best) {
			count++
		} else if score <= best[count-1].score {
			continue
		}
		index := count - 1
		for index > 0 && score > best[index-1].score {
			best[index] = best[index-1]
			index--
		}
		best[index] = candidate{path: path, score: score}
	}
	pq.ranked = pq.ranked[:0]
	for index, match := range best[:count] {
		pq.ranked = append(pq.ranked, scored{a.fileItem(match.path), match.score, index})
	}
	return pq.ranked
}

func paletteItemKey(it palItem) string {
	if it.group == "文件符号" || it.group == "工作区符号" {
		return it.group + "\x00" + it.title + "\x00" + it.right
	}
	if it.path != "" {
		return it.path
	}
	return it.group + "\x00" + it.title
}

type palettePreviewWork struct{ path string }

func (a *App) filePreview(p string, n int) []string {
	pq := &a.pq
	if pq.preview != p {
		pq.preview, pq.previewLines = p, nil
	}
	if pq.previewLines != nil {
		return pq.previewLines
	}
	if pq.previewWork == nil {
		job := &palettePreviewWork{path: p}
		pq.previewWork = job
		fs := a.ide.fs
		a.bg("读取文件预览", func() func() {
			defer diag.SpanSlow("ide", "读取文件预览", 100*time.Millisecond)()
			text, err := readPreviewPrefix(fs, job.path)
			if err != nil {
				text = "无法预览：" + friendlyReadErr(err)
			}
			lines := strings.SplitN(text, "\n", n+1)
			lines = lines[:min(n, len(lines))]
			for i, l := range lines {
				lines[i] = strings.ReplaceAll(strings.TrimSuffix(l, "\r"), "\t", "    ")
			}
			return func() {
				if pq.previewWork != job {
					return
				}
				pq.previewWork = nil
				if a.ide.fs == fs && pq.preview == job.path {
					pq.previewLines = lines
				}
			}
		})
	}
	if pq.previewLines != nil {
		return pq.previewLines
	}
	return []string{"正在读取预览…"}
}

func readPreviewPrefix(fs workspace.FS, path string) (string, error) {
	const limit = 32 << 10
	if diskBacked(fs, path) {
		f, err := os.Open(fs.Abs(path))
		if err != nil {
			return "", err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, limit))
		return strings.ToValidUTF8(string(b), ""), err
	}
	text, err := fs.Read(path)
	return strings.ToValidUTF8(text[:min(len(text), limit)], ""), err
}
