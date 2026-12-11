package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"gode/internal/workspace"
)

// treeLine 是文件树虚拟列表的一行。
type treeLine struct {
	entry   workspace.Entry
	compact bool
	tail    string // 紧凑文件夹链尾
	label   string
	depth   int
	newKind string // new / newdir / rename
}

type treeLineKey struct {
	project, filter      string
	operation, dir, path string
	rootShut, multiRoot  bool
	locating             bool
}

func (d *ide) treeLineOpenMatches() bool {
	count := 0
	for dir, expanded := range d.open {
		if !expanded {
			continue
		}
		if !d.treeOpenSet[dir] {
			return false
		}
		count++
	}
	return count == len(d.treeOpenSet)
}

func (a *App) treeLineCache() []treeLine {
	d := a.ide
	key := treeLineKey{
		project: d.fs.Name(), filter: d.fltKey,
		operation: a.fo.kind, dir: a.fo.dir, path: a.fo.path,
		rootShut: d.rootShut, multiRoot: a.multiRoot(),
		locating: a.fo.locate != nil,
	}
	sameOpen := d.treeLineOpenMatches()
	if sameOpen && key == d.treeLineKey && d.treeLineBuf != nil {
		return d.treeLineBuf
	}
	if !sameOpen {
		d.treeOpenSet = make(map[string]bool)
		for dir, expanded := range d.open {
			if expanded {
				d.treeOpenSet[dir] = true
			}
		}
	}
	d.treeLineBuf = a.buildTreeLines()
	d.treeLineKey = key
	return d.treeLineBuf
}

func (a *App) buildTreeLines() []treeLine {
	d := a.ide
	d.treeOpRow = -1
	if d.rootShut {
		return nil
	}
	out := []treeLine{}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if o := a.fo; o.newEntry() && o.locate == nil && o.dir == dir && !(dir == "" && a.multiRoot()) {
			d.treeOpRow = len(out)
			out = append(out, treeLine{depth: depth, newKind: o.kind})
		}
		for _, e := range d.listing(dir) {
			if e.Dir && a.fo.kind != "rename" {
				if tail, label, compact := d.compactFolderTail(e.Path, a.fo.dir); compact {
					out = append(out, treeLine{entry: e, compact: true, tail: tail, label: label, depth: depth})
					if d.open[tail] {
						walk(tail, depth+1)
					}
					continue
				}
			}
			if a.fo.kind == "rename" && a.fo.path == e.Path {
				d.treeOpRow = len(out)
				out = append(out, treeLine{entry: e, depth: depth, newKind: "rename"})
				if e.Dir && d.open[e.Path] {
					walk(e.Path, depth+1)
				}
				continue
			}
			out = append(out, treeLine{entry: e, depth: depth})
			if e.Dir && d.open[e.Path] {
				walk(e.Path, depth+1)
			}
		}
	}
	if a.multiRoot() {
		for _, e := range d.listing("") {
			if e.Dir {
				out = append(out, treeLine{entry: e, depth: 0})
				if d.open[e.Path] {
					walk(e.Path, 1)
				}
			}
		}
	} else {
		walk("", 0)
	}
	return out
}

func treeLinePath(ln treeLine) string {
	if ln.compact {
		return ln.tail
	}
	if ln.newKind != "" && ln.entry.Path == "" {
		return ""
	}
	return ln.entry.Path
}

func (ln treeLine) represents(path string) bool {
	if path == "" {
		return false
	}
	return path == ln.entry.Path || ln.compact && (path == ln.tail ||
		strings.HasPrefix(path, ln.entry.Path+"/") && strings.HasPrefix(ln.tail, path+"/"))
}

func (a *App) treeLineAt(c *ui.Context, ln treeLine, row int, fileDir string) {
	switch ln.newKind {
	case "new", "newdir":
		a.fileOpInput(c, ln.depth, ln.newKind == "newdir", "file")
		return
	case "rename":
		a.fileOpInput(c, ln.depth, ln.entry.Dir, fileIcon(ln.entry.Name))
		return
	}
	if ln.compact {
		a.treeCompactRow(c, ln, row, fileDir)
		return
	}
	a.treeRow(c, ln.entry, ln.depth, row, fileDir, "")
}
