// Package workspace 是 IDE 形态与后端共用的文件系统抽象:演示模式用内存里的沙盒项目,
// 真实模式读磁盘。所有「列目录 / 读文件 / 写文件」都经过它,界面不直接碰 os。
package workspace

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Entry 是目录里的一项。
type Entry struct {
	Name string
	Path string // 相对项目根,斜杠分隔
	Dir  bool
}

// FS 是项目文件系统。路径一律是相对项目根的斜杠路径("src/router.rs"),根自己是 ""。
type FS interface {
	Name() string // 项目名(根目录名)
	List(dir string) ([]Entry, error)
	Read(p string) (string, error)
	Write(p, content string) error
	Abs(p string) string // 绝对路径(演示项目是虚拟路径)
}

// sortEntries:文件夹在前,同类按名字(不区分大小写)。
func sortEntries(es []Entry) {
	sort.Slice(es, func(i, j int) bool {
		if es[i].Dir != es[j].Dir {
			return es[i].Dir
		}
		return strings.ToLower(es[i].Name) < strings.ToLower(es[j].Name)
	})
}

// ───────── 内存(演示) ─────────

// Mem 是内存里的项目:文件内容在 map 里,目录由路径推出。
type Mem struct {
	mu    sync.RWMutex
	name  string
	files map[string]string
	dirs  map[string]bool // 空目录
	// Prefer 指定根目录里这些名字优先排列(演示项目按设计稿的顺序摆放),其余按默认规则。
	Prefer []string
}

// NewMem 用文件表建一个内存项目。
func NewMem(name string, files map[string]string, emptyDirs ...string) *Mem {
	m := &Mem{name: name, files: map[string]string{}, dirs: map[string]bool{}}
	for k, v := range files {
		m.files[k] = v
	}
	for _, d := range emptyDirs {
		m.dirs[d] = true
	}
	return m
}

func (m *Mem) Name() string        { return m.name }
func (m *Mem) Abs(p string) string { return path.Join("/demo", m.name, p) }

func (m *Mem) List(dir string) ([]Entry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	prefix := ""
	if dir != "" {
		prefix = strings.TrimSuffix(dir, "/") + "/"
	}
	seen := map[string]bool{}
	var out []Entry
	add := func(rel string, isDir bool) {
		if !strings.HasPrefix(rel, prefix) {
			return
		}
		rest := rel[len(prefix):]
		if rest == "" {
			return
		}
		name, tail, nested := strings.Cut(rest, "/")
		if seen[name] {
			return
		}
		seen[name] = true
		out = append(out, Entry{Name: name, Path: prefix + name, Dir: nested && tail != "" || isDir})
	}
	for f := range m.files {
		add(f, false)
	}
	for d := range m.dirs {
		add(d, true)
	}
	if dir != "" && len(out) == 0 {
		if _, ok := m.dirs[dir]; !ok {
			return nil, os.ErrNotExist
		}
	}
	sortEntries(out)
	if dir == "" && len(m.Prefer) > 0 {
		rank := func(n string) int {
			for i, p := range m.Prefer {
				if p == n {
					return i
				}
			}
			return len(m.Prefer)
		}
		sort.SliceStable(out, func(i, j int) bool { return rank(out[i].Name) < rank(out[j].Name) })
	}
	return out, nil
}

func (m *Mem) Read(p string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.files[p]
	if !ok {
		return "", os.ErrNotExist
	}
	return s, nil
}

func (m *Mem) Write(p, content string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[p] = content
	return nil
}

// ───────── 磁盘 ─────────

// OS 是磁盘上的项目。
type OS struct{ root string }

// NewOS 以 root 为项目根。
func NewOS(root string) *OS { return &OS{root: filepath.Clean(root)} }

func (o *OS) Name() string        { return filepath.Base(o.root) }
func (o *OS) Abs(p string) string { return filepath.Join(o.root, filepath.FromSlash(p)) }

// 列目录时跳过的噪音目录(与旧版文件树的忽略规则一致)。
var ignored = map[string]bool{".git": true, "node_modules": true, "target": true, ".DS_Store": true, "dist": false}

func TreeIgnored(name string) bool { return ignored[name] }

func (o *OS) List(dir string) ([]Entry, error) {
	return o.list(dir, false)
}

func (o *OS) list(dir string, includeIgnored bool) ([]Entry, error) {
	des, err := os.ReadDir(o.Abs(dir))
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, de := range des {
		n := de.Name()
		if !includeIgnored && TreeIgnored(n) {
			continue
		}
		out = append(out, Entry{Name: n, Path: path.Join(dir, n), Dir: de.IsDir()})
	}
	sortEntries(out)
	return out, nil
}

// MaxRead 是差异、批量替换等操作使用的单文件预算。
const MaxRead = 8 << 20

// ErrTooLarge 表示文件超过读取上限。
var ErrTooLarge = errors.New("文件过大")

func (o *OS) Read(p string) (string, error) {
	return readDiskFile(o.Abs(p))
}

// ReadContext 与 FS.Read 一样读取整个文件，允许在磁盘读取过程中取消。
func ReadContext(ctx context.Context, fs FS, path string) (string, error) {
	return ReadLimitContext(ctx, fs, path, math.MaxInt)
}

// ReadLimit 在磁盘文件分配内容缓冲区之前检查大小。
func ReadLimit(fs FS, path string, limit int) (string, error) {
	return ReadLimitContext(context.Background(), fs, path, limit)
}

func ReadLimitContext(ctx context.Context, fs FS, path string, limit int) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if name, ok := diskPath(fs, path); ok {
		return readFileContext(ctx, name, limit)
	}
	text, err := fs.Read(path)
	if err == nil && len(text) > limit {
		return "", ErrTooLarge
	}
	return text, err
}

func diskPath(fs FS, path string) (string, bool) {
	switch v := fs.(type) {
	case *OS:
		return v.Abs(path), true
	case *WithExternal:
		if IsExternalPath(path) {
			return filepath.Clean(path), true
		}
		return diskPath(v.base, path)
	case *Multi:
		if i, rel, ok := v.Split(path); ok {
			return diskPath(v.roots[i].FS, rel)
		}
	}
	return "", false
}

func readDiskFile(path string) (string, error) {
	return readFileContext(context.Background(), path, math.MaxInt)
}

type textReader struct {
	ctx    context.Context
	source io.Reader
}

func (reader textReader) Read(buffer []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	return reader.source.Read(buffer)
}

func readFileContext(ctx context.Context, path string, limit int) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("不是可读的普通文件")
	}
	if st.Size() > int64(limit) {
		return "", ErrTooLarge
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if ctx.Done() != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return readSizedText(textReader{ctx: ctx, source: f}, int(st.Size()), limit)
	}
	return readSizedText(f, int(st.Size()), limit)
}

func readSizedText(reader io.Reader, size, limit int) (string, error) {
	var text strings.Builder
	text.Grow(size)
	scratch := make([]byte, min(max(size, 512), 32<<10))
	count, err := io.CopyBuffer(&text, io.LimitReader(reader, int64(limit)), scratch)
	if err == nil && count == int64(limit) {
		var extra [1]byte
		if read, probeErr := io.ReadFull(reader, extra[:]); read != 0 {
			return "", ErrTooLarge
		} else if probeErr != io.EOF {
			err = probeErr
		}
	}
	return text.String(), err
}

var (
	ErrReadOnly    = errors.New("文件为只读，请取消只读属性后重试。")
	ErrFileChanged = errors.New("保存时磁盘内容已变化，请先比较差异。")
)

// WriteAfterRead 复用保存前已核对的原始字节，供 Windows 原位写入前再次比对。
func WriteAfterRead(fs FS, path, original, content string) error {
	if runtime.GOOS == "windows" {
		if name, ok := diskPath(fs, path); ok {
			return writeDiskFile(name, content, &original)
		}
	}
	return fs.Write(path, content)
}

// Write 优先用同一目录的临时文件替换目标。
func (o *OS) Write(p, content string) error {
	return writeDiskFile(o.Abs(p), content, nil)
}

func writeDiskFile(name, content string, original *string) error {
	info, err := os.Lstat(name)
	if err == nil && info.Mode()&os.ModeSymlink != 0 {
		// 读取时会跟随链接，保存也应更新同一个文件。
		name, err = filepath.EvalSymlinks(name)
		if err != nil {
			return err
		}
		info, err = os.Stat(name)
		if err != nil {
			return err
		}
	}
	mode := os.FileMode(0o644)
	switch {
	case err == nil:
		if info.IsDir() {
			return errors.New("不能向文件夹写入")
		}
		if !info.Mode().IsRegular() {
			return errors.New("只能保存普通文件")
		}
		if runtime.GOOS == "windows" && info.Mode().Perm()&0o200 == 0 {
			return ErrReadOnly
		}
		if original != nil && info.Size() != int64(len(*original)) {
			return ErrFileChanged
		}
		mode = 0o600 // 内容写完后再恢复原文件的权限。
	case original != nil || !errors.Is(err, os.ErrNotExist):
		return err
	}
	tmp := filepath.Join(filepath.Dir(name), ".gode-"+rand.Text()+".tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	_, err = f.WriteString(content)
	if err == nil && info != nil {
		err = f.Chmod(info.Mode().Perm())
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if original != nil {
		// 写大文件的临时副本时，日志可能已经追加或轮转。
		current, err := os.Lstat(name)
		if err != nil {
			return err
		}
		if !current.Mode().IsRegular() || current.Size() != info.Size() || !current.ModTime().Equal(info.ModTime()) {
			return ErrFileChanged
		}
	}
	if err := os.Rename(tmp, name); err != nil {
		return handleReplaceError(name, content, original, info, err)
	}
	return nil
}
