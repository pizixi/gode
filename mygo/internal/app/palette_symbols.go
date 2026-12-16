package app

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"gode/internal/diag"
	"gode/internal/symbols"
)

type paletteSymbols struct {
	file                          string
	filesEpoch, symEpoch, version uint64
	cancel                        context.CancelFunc
	hits                          []defHit
	done, capped                  bool
	query                         string
	results                       []palItem
}

func (pq *palState) stopSymbolSearch() {
	if pq.symbols != nil {
		pq.symbols.cancel()
		pq.symbols = nil
	}
}

// 在一次面板会话内按目标复用符号表。继续输入只筛选名称，不重复读项目。
func (a *App) paletteSymbolItems(query string) ([]palItem, bool) {
	d, pq := a.ide, &a.pq
	workspace := strings.HasPrefix(query, "#")
	file, needle, hasAt := strings.Cut(query, "@")
	if workspace {
		file, needle = "", query[1:]
	} else if !hasAt {
		return nil, false
	}
	if strings.ContainsAny(needle, "/\\") {
		return nil, false
	}
	var files []string
	var version uint64
	if workspace {
		files = a.paletteFiles()
		if files == nil {
			pq.fileHint = paletteScanningHint
			return nil, true
		}
	} else {
		if file == "" {
			tab := d.cur()
			if !isFileTab(tab) || tab.diff || tab.buf == nil {
				return nil, false
			}
			file = tab.path
		} else {
			matches := a.rankedPaletteFiles(filepath.ToSlash(strings.TrimSpace(file)))
			if len(matches) == 0 {
				return nil, false
			}
			file = matches[0].path
		}
		if tab := d.tab(file); tab != nil && tab.buf != nil {
			version = tab.buf.Version() + 1
		}
		files = []string{file}
	}
	job := pq.symbols
	if job == nil || job.file != file || job.filesEpoch != d.filesEpoch || job.symEpoch != d.symEpoch || job.version != version {
		pq.stopSymbolSearch()
		if !a.paletteOn {
			return nil, true
		}
		ctx, cancel := context.WithCancel(context.Background())
		job = &paletteSymbols{file: file, filesEpoch: d.filesEpoch, symEpoch: d.symEpoch, version: version, cancel: cancel}
		pq.symbols = job
		index := d.indexSnapshot()
		capped := workspace && d.pickerCatalog.capped
		a.bg("快速打开符号", func() func() {
			defer cancel()
			defer diag.SpanSlow("ide", "快速打开符号", 150*time.Millisecond)()
			var hits []defHit
			scanned := 0
			for _, p := range files {
				if ctx.Err() != nil {
					return nil
				}
				if symbols.Lang(p) == "" {
					continue
				}
				if scanned >= 600 {
					capped = true
					break
				}
				scanned++
				for _, symbol := range index.fileSyms(p) {
					if len(hits) >= 20000 {
						capped = true
						break
					}
					hits = append(hits, defHit{path: p, sym: symbol})
				}
				if len(hits) >= 20000 {
					break
				}
			}
			return func() {
				if pq.symbols == job && d.fs == index.fs {
					job.hits, job.capped, job.done = hits, capped, true
				}
			}
		})
	}
	if !job.done {
		pq.fileHint = "正在查找符号…"
		return nil, true
	}
	if job.capped {
		pq.fileHint = "已达符号索引上限"
	}
	if job.query != needle || job.results == nil {
		job.query = needle
		job.results = a.rankSymbols(job.hits, strings.TrimSpace(needle), workspace)
	}
	return job.results, true
}

func (a *App) rankSymbols(hits []defHit, query string, workspace bool) []palItem {
	group := "文件符号"
	if workspace {
		group = "工作区符号"
	}
	indexes := make([]int, 0, 20)
	var scores [20]int
	filter := []rune(strings.ToLower(query))
	for i, hit := range hits {
		score := fuzzyScore(filter, hit.sym.Name)
		if score < 0 || len(indexes) == len(scores) && score <= scores[len(scores)-1] {
			continue
		}
		if len(indexes) < len(scores) {
			indexes = append(indexes, i)
		}
		at := len(indexes) - 1
		for at > 0 && score > scores[at-1] {
			scores[at], indexes[at] = scores[at-1], indexes[at-1]
			at--
		}
		scores[at], indexes[at] = score, i
	}
	items := make([]palItem, 0, len(indexes))
	for _, i := range indexes {
		h := hits[i]
		s := h.sym
		items = append(items, palItem{group: group, icon: "cube", title: s.Name, desc: s.Detail, right: h.path + ":" + itoa(s.Line+1), run: func() {
			a.jumpTo(h.path, s.Line, s.Col, s.Col+len(s.Name))
			a.revealWorkspace()
		}})
	}
	return items
}
