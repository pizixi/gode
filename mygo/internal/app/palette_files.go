package app

import (
	"context"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"gode/internal/diag"
	"gode/internal/workspace"
)

type fileListScan struct {
	cancel  context.CancelFunc
	ignored bool
}

func (a *App) paletteFiles() []string {
	d := a.ide
	if a.pq.demoScanning {
		return nil
	}
	includeIgnored := a.pq.includeIgnored
	if d.pickerCatalog.files != nil && d.pickerCatalog.ignored == includeIgnored {
		return d.pickerCatalog.files
	}
	if d.filesScan != nil {
		if d.filesScan.ignored == includeIgnored {
			return nil
		}
		d.filesScan.cancel()
		d.filesScan = nil
	}
	roots := a.searchRoots()
	if a.win == nil {
		files, capped := collectSearchCatalog(context.Background(), d.fs, projectFileLimit, includeIgnored, roots)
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
		files, truncated := collectSearchCatalog(ctx, fs, projectFileLimit, includeIgnored, roots)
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
	if pq.rankQ == q && pq.rankEpoch == a.ide.filesEpoch {
		return pq.ranked
	}
	pq.rankQ, pq.rankEpoch = q, a.ide.filesEpoch
	type candidate struct {
		path  string
		score int
	}
	var matches []candidate
	for _, p := range paths {
		if rank := fuzzy(q, p); rank >= 0 {
			matches = append(matches, candidate{path: p, score: rank + fileNameBonus(q, p)})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	pq.ranked = pq.ranked[:0]
	for i, match := range matches[:min(20, len(matches))] {
		pq.ranked = append(pq.ranked, scored{a.fileItem(match.path), match.score, i})
	}
	return pq.ranked
}

func paletteItemKey(it palItem) string {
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
