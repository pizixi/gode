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
	nested  bool
	tail    string // 紧凑文件夹链尾
	label   string
	depth   int
	newKind string // new / newdir / rename
}

type treeLineKey struct {
	project              string
	operation, dir, path string
	rootShut, multiRoot  bool
	locating             bool
	nesting              bool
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
		project:   d.fs.Name(),
		operation: a.fo.kind, dir: a.fo.dir, path: a.fo.path,
		rootShut: d.rootShut, multiRoot: a.multiRoot(),
		locating: a.fo.locate != nil,
		nesting:  a.fileNesting(),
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
	nest := a.fileNesting() && a.fo.kind == "" && !d.fltActive()
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if o := a.fo; o.newEntry() && o.locate == nil && o.dir == dir && !(dir == "" && a.multiRoot()) {
			d.treeOpRow = len(out)
			out = append(out, treeLine{depth: depth, newKind: o.kind})
		}
		entries := d.listing(dir)
		var groups map[string][]workspace.Entry
		var child map[string]bool
		if nest {
			groups, child = nestEntries(entries)
		}
		for _, e := range entries {
			if child[e.Name] {
				continue
			}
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
			children := groups[e.Name]
			out = append(out, treeLine{entry: e, depth: depth, nested: len(children) > 0})
			if len(children) > 0 {
				for _, item := range children {
					if d.revealTo == item.Path {
						d.open[e.Path] = true
					}
				}
				if d.open[e.Path] {
					for _, item := range children {
						out = append(out, treeLine{entry: item, depth: depth + 1})
					}
				}
			}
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
		a.fileOpInput(c, ln.depth, ln.newKind == "newdir")
		return
	case "rename":
		a.fileOpInput(c, ln.depth, ln.entry.Dir)
		return
	}
	if ln.compact {
		a.treeCompactRow(c, ln, row, fileDir)
		return
	}
	a.treeRow(c, ln.entry, ln.depth, row, fileDir, "", ln.nested)
}

const pFileNesting = "explorer.fileNesting"

func (a *App) fileNesting() bool { return a.prefs != nil && a.projectBool(pFileNesting, false) }

// 只处理同一目录的可见项，避免改变文件的真实路径和文件操作目标。
func nestEntries(entries []workspace.Entry) (map[string][]workspace.Entry, map[string]bool) {
	files := make(map[string]bool, len(entries))
	for _, e := range entries {
		if !e.Dir {
			files[e.Name] = true
		}
	}
	groups := make(map[string][]workspace.Entry)
	children := make(map[string]bool)
	for _, e := range entries {
		if e.Dir {
			continue
		}
		parent := nestOwner(e.Name, files)
		if parent == "" || !files[parent] || files[nestOwner(parent, files)] {
			continue
		}
		groups[parent] = append(groups[parent], e)
		children[e.Name] = true
	}
	return groups, children
}

func nestOwner(name string, files map[string]bool) string {
	switch name {
	case "go.sum":
		return "go.mod"
	case "Cargo.lock":
		return "Cargo.toml"
	case "yarn.lock", "pnpm-lock.yaml", "package-lock.json", "bun.lock":
		return "package.json"
	}
	if base, ok := strings.CutSuffix(name, "_test.go"); ok {
		return base + ".go"
	}
	if strings.HasPrefix(name, "tsconfig.") && name != "tsconfig.json" && strings.HasSuffix(name, ".json") {
		return "tsconfig.json"
	}
	if base, ok := strings.CutSuffix(name, ".module.css"); ok {
		for _, suffix := range []string{".tsx", ".jsx", ".vue"} {
			if files[base+suffix] {
				return base + suffix
			}
		}
	}
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx"} {
		if stem, ok := strings.CutSuffix(name, ext); ok {
			for _, suffix := range []string{".test", ".spec"} {
				if base, ok := strings.CutSuffix(stem, suffix); ok {
					return base + ext
				}
			}
		}
	}
	return ""
}
