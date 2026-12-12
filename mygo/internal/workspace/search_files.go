package workspace

import (
	"context"
	"strings"
)

// ListForSearch 在包含忽略项时绕过文件树预先隐藏的目录，再由 SearchableEntry 决定是否递归。
func ListForSearch(fs FS, dir string, includeIgnored bool) ([]Entry, error) {
	if includeIgnored {
		switch root := Unwrap(fs).(type) {
		case *OS:
			return root.list(dir, true)
		case *Multi:
			return root.list(dir, true)
		}
	}
	return fs.List(dir)
}

// SearchableEntry 是文件查找和内容搜索共用的默认路径规则。
func SearchableEntry(e Entry, includeIgnored bool) bool {
	if strings.EqualFold(e.Name, ".git") {
		return false
	}
	if includeIgnored {
		return true
	}
	if strings.HasPrefix(e.Name, ".") {
		return false
	}
	if e.Dir {
		switch e.Name {
		case "target", "node_modules", "dist", "build", "vendor":
			return false
		}
	}
	return true
}

// SearchFiles 枚举有界的候选路径，目录读取失败时保留其余候选。
func SearchFiles(ctx context.Context, fs FS, limit int, includeIgnored bool) ([]string, bool) {
	return FilteredSearchFiles(ctx, fs, limit, includeIgnored, nil)
}

type EntryFilter func(Entry) bool

func FilteredSearchFiles(ctx context.Context, fs FS, limit int, includeIgnored bool, keep EntryFilter) ([]string, bool) {
	out := []string{}
	bytes := 0
	var walk func(dir string) bool
	walk = func(dir string) bool {
		if ctx.Err() != nil {
			return false
		}
		entries, err := ListForSearch(fs, dir, includeIgnored)
		if err != nil {
			return true
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return false
			}
			if !SearchableEntry(e, includeIgnored) || keep != nil && !keep(e) {
				continue
			}
			if e.Dir {
				if !walk(e.Path) {
					return false
				}
				continue
			}
			if len(out) >= limit || bytes+len(e.Path) > 8<<20 {
				return false
			}
			out = append(out, e.Path)
			bytes += len(e.Path)
		}
		return true
	}
	complete := walk("")
	return out, !complete
}
