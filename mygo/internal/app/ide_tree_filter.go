package app

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
	"gode/internal/workspace"
)

var treeLog = diag.L("ide-tree")

// 文件树内联过滤(设计稿 ide-nav 三区清单「左栏 · 过滤文件」):
// 「更多操作 → 过滤文件」或树内 Ctrl/⌘+F 展开过滤条,输入即缩小树——只留命中的文件和它们的祖先目录,目录一律展开;
// 文件夹名命中则整个文件夹的内容都留着。Esc 清空并收起,清空关键字树恢复原来的展开状态(不改用户的展开 / 折叠)。

// fltActive 过滤条已展开且有关键字。
func (d *ide) fltActive() bool { return d.fltOpen && strings.TrimSpace(d.flt) != "" }

// treeFilterStep 在过滤命中文件间上下移动(需先有过滤关键字)。
func (a *App) treeFilterStep(dy int) {
	d := a.ide
	if !d.fltActive() || d.rootShut || dy != 1 && dy != -1 {
		return
	}
	d.fltCompute(a.treeFilterFiles())
	result := &d.fltResult
	if result.count == 0 {
		return
	}
	index, selected := result.index[d.sel]
	if !selected || result.rows[index].Dir {
		index = 0
		if dy > 0 {
			index = -1
		}
	}
	for {
		index = (index + dy + len(result.rows)) % len(result.rows)
		if !result.rows[index].Dir {
			break
		}
	}
	d.sel = result.rows[index].Path
	d.revealTo = d.sel
	a.filesFocus = true
	treeLog.Info("过滤命中间移动", "path", d.sel)
}

func (a *App) toggleTreeFilter() {
	d := a.ide
	d.fltOpen = !d.fltOpen
	if d.fltOpen {
		d.fltInput.Focus()
	} else {
		d.resetTreeFilter()
		d.treeMore.Focus()
	}
	treeLog.Info("文件树过滤", "展开", d.fltOpen)
}

func (d *ide) resetTreeFilter() {
	d.flt = ""
	d.fltResult = treeFilterResult{}
	d.filterLast = nil
}

func (d *ide) clearTreeFilter() {
	d.resetTreeFilter()
	d.fltInput.Focus()
}

type treeFilterResult struct {
	query string
	epoch uint64
	rows  []workspace.Entry
	index map[string]int
	count int
}

// fltCompute 算出该显示哪些路径,按「关键字 + 文件清单」缓存。
func (d *ide) fltCompute(files []string) {
	query := strings.ToLower(strings.TrimSpace(d.flt))
	if d.fltResult.query == query && d.fltResult.epoch == d.filesEpoch && d.fltResult.index != nil {
		return
	}
	hits := make([]int, 0, min(len(files), d.fltResult.count))
	for index, file := range files {
		if strings.Contains(strings.ToLower(file), query) {
			hits = append(hits, index)
		}
	}
	capacity := len(hits) + len(hits)/8
	result := treeFilterResult{
		query: query, epoch: d.filesEpoch, count: len(hits),
		rows: make([]workspace.Entry, 0, capacity), index: make(map[string]int, capacity),
	}
	for _, index := range hits {
		file := files[index]
		start := 0
		for offset := range len(file) {
			if file[offset] != '/' {
				continue
			}
			dir := file[:offset]
			if _, exists := result.index[dir]; !exists {
				result.index[dir] = len(result.rows)
				result.rows = append(result.rows, workspace.Entry{Name: file[start:offset], Path: dir, Dir: true})
			}
			start = offset + 1
		}
		result.index[file] = len(result.rows)
		result.rows = append(result.rows, workspace.Entry{Name: file[start:], Path: file})
	}
	d.fltResult = result
}

type treeFilterScan struct {
	cancel context.CancelFunc
	stale  bool
}

func (a *App) treeFilterFiles() []string {
	desk := a.ide
	if desk.filesCache != nil || a.win == nil {
		return desk.allFiles()
	}
	if desk.filterScan == nil {
		ctx, cancel := context.WithCancel(context.Background())
		scan := &treeFilterScan{cancel: cancel}
		desk.filterScan = scan
		fs, wait := desk.fs, desk.filterNext.Sub(a.now())
		desk.filterNext = a.now().Add(max(wait, 0) + time.Second)
		a.bg("更新文件树过滤清单", func() func() {
			if wait > 0 {
				select {
				case <-ctx.Done():
					return nil
				case <-time.After(wait):
				}
			}
			defer cancel()
			defer diag.SpanSlow("ide", "更新文件树过滤清单", 150*time.Millisecond)()
			files, _ := collectProjectFiles(ctx, fs)
			return func() {
				if desk.filterScan != scan {
					return
				}
				desk.filterScan, desk.fltResult = nil, treeFilterResult{}
				if desk.fltActive() {
					desk.filterLast = files
				}
				if !scan.stale {
					desk.filesCache = files
					desk.filesEpoch++
				}
			}
		})
	}
	return desk.filterLast
}

// treeFilterBar 过滤条:输入框 + 命中数 + 清除。
func (a *App) treeFilterBar(c *ui.Context) {
	d := a.ide
	if !d.fltOpen {
		return
	}
	t := a.tk
	ui.Row(c).Key("tree-flt").Height(theme.Px(28)).PaddingX(8).Gap(5).AlignItems(ui.Center).Children(func() {
		box := ui.Row(c).Key("tree-flt-box").Grow(1).MinWidth(0).Height(theme.Px(22)).PaddingX(6).Gap(5).AlignItems(ui.Center).
			Background(t.Fill1).Radius(t.RSm()).Border(1, t.Ac)
		box.Children(func() {
			kit.Ic(c, "filter", kit.S12).TextColor(t.Tx3)
			in := ui.TextInputBase(c.Key("tree-flt-in"), &d.flt).Bind(&d.fltInput).Label("过滤文件名").Grow(1).MinWidth(0).FontSize(theme.FsBody).
				Background(ui.Transparent).BorderWidth(0).Padding(0).FocusRing(false).AutoFocus().Placeholder("过滤文件名…")
			in.OnShortcut(0, ui.KeyEscape, a.toggleTreeFilter)
			if d.fltActive() {
				in.OnShortcut(0, ui.KeyUp, func() { a.treeFilterStep(-1) })
				in.OnShortcut(0, ui.KeyDown, func() { a.treeFilterStep(1) })
				d.fltCompute(a.treeFilterFiles())
				ui.Text(c, itoa(d.fltResult.count)+" 项").FontSize(theme.FsCap).TextColor(t.Tx3).Shrink(0)
				kit.Ib(c, "x", kit.IbOpt{Small: true, Tip: "清空"}).OnClick(d.clearTreeFilter)
			} else {
				d.fltResult = treeFilterResult{}
			}
		})
	})
}

func (a *App) treeFiltered(c *ui.Context, fileDir string) ui.Element {
	d := a.ide
	d.fltCompute(a.treeFilterFiles())
	result := d.fltResult
	if result.count == 0 {
		d.treeList.Key = nil
		return sideVScroll(c, "files", &d.treeSt).Grow(1).MinHeight(0).Children(func() {
			if d.filterScan != nil && d.filterLast == nil {
				ui.Text(c, "正在查找文件…").TextColor(a.tk.Tx3).FontSize(theme.FsCap)
				return
			}
			ui.Column(c).Key("tree-flt-empty").PaddingX(14).PaddingY(10).Gap(6).Children(func() {
				ui.Text(c, "没有名称含「"+strings.TrimSpace(d.flt)+"」的文件").TextColor(a.tk.Tx3).FontSize(theme.FsCap)
				kit.Btn(c, "清空过滤", kit.BtnOpt{Small: true}).OnClick(d.clearTreeFilter)
			})
		})
	}
	if index, ok := result.index[d.revealTo]; ok {
		d.treeHit = index
	}
	rows := result.rows
	d.treeList.Key = func(index int) any { return rows[index].Path }
	list := ui.List(c, &d.treeList, len(result.rows), func(index int) {
		entry := result.rows[index]
		a.treeRow(c, entry, strings.Count(entry.Path, "/"), index, fileDir, result.query, false)
	}).Grow(1).MinHeight(0).TrackScroll(&d.treeSt)
	return kit.ApplyNativeScroll(c, sideScrollEdge(c, list), &d.treeSt, false, true)
}
