package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gode/internal/diag"
)

const (
	historyMaxFile = 2 << 20
	historyBudget  = 64 << 20
	historyPerPath = 20
)

// 磁盘只保存旧文本。路径散列、时间和来源编码在文件名中，避免额外的索引写入。
type fileHistory struct {
	dir      string
	mu       sync.Mutex
	entries  []historyEntry
	revision atomic.Uint64
}

func newFileHistory(home string) *fileHistory {
	return &fileHistory{dir: filepath.Join(home, "history")}
}

type historyEntry struct {
	key, digest, source, file string
	when                      time.Time
	size                      int64
}

func historyKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(path)))
}

func (h *fileHistory) load() error {
	if h.entries != nil {
		return nil
	}
	files, err := os.ReadDir(h.dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var entries []historyEntry
	for _, file := range files {
		if !file.Type().IsRegular() || !strings.HasSuffix(file.Name(), ".txt") {
			continue
		}
		fields := strings.Split(strings.TrimSuffix(file.Name(), ".txt"), "-")
		if len(fields) != 4 || len(fields[1]) != 64 || len(fields[2]) != 64 {
			continue
		}
		ns, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		info, err := file.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		entries = append(entries, historyEntry{key: fields[1], digest: fields[2], source: fields[3], file: file.Name(), when: time.Unix(0, ns), size: info.Size()})
	}
	slices.SortFunc(entries, func(a, b historyEntry) int { return b.when.Compare(a.when) })
	h.entries = append([]historyEntry{}, entries...)
	return nil
}

func (h *fileHistory) list(path string) ([]historyEntry, error) {
	key := historyKey(path)
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.load(); err != nil {
		return nil, err
	}
	var out []historyEntry
	for _, entry := range h.entries {
		if entry.key == key {
			out = append(out, entry)
		}
	}
	return out, nil
}

func (h *fileHistory) record(path, source, text string) {
	if h == nil || len(text) > historyMaxFile {
		return
	}
	defer diag.SpanSlow("history", "记录本地历史", 150*time.Millisecond)()
	if err := h.write(path, source, text, time.Now()); err != nil {
		diag.L("history").Warn("本地历史写入失败", "err", err)
	}
}

func (h *fileHistory) write(path, source, text string, now time.Time) error {
	key, digest := historyKey(path), fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.load(); err != nil {
		return err
	}
	for _, entry := range h.entries {
		if entry.key != key {
			continue
		}
		if entry.digest == digest || source == "保存前" && entry.source == source && now.Sub(entry.when) >= 0 && now.Sub(entry.when) < 30*time.Second {
			return nil
		}
		break
	}
	if err := os.MkdirAll(h.dir, 0700); err != nil {
		return err
	}
	name := fmt.Sprintf("%d-%s-%s-%s.txt", now.UnixNano(), key, digest, source)
	tmp, err := os.CreateTemp(h.dir, ".history-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(text)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(h.dir, name)); err != nil {
		return err
	}
	entry := historyEntry{key: key, digest: digest, file: name, source: source, when: now, size: int64(len(text))}
	h.entries = slices.Insert(h.entries, 0, entry)
	var total int64
	counts := make(map[string]int)
	var cleanupErr error
	h.entries = slices.DeleteFunc(h.entries, func(e historyEntry) bool {
		counts[e.key]++
		total += e.size
		if counts[e.key] <= historyPerPath && total <= historyBudget {
			return false
		}
		if err := os.Remove(filepath.Join(h.dir, e.file)); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleanupErr = err
			return false
		}
		total -= e.size
		return true
	})
	h.revision.Add(1)
	return cleanupErr
}

func (h *fileHistory) read(entry historyEntry) (string, error) {
	f, err := os.Open(filepath.Join(h.dir, entry.file))
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, historyMaxFile+1))
	if err != nil {
		return "", err
	}
	if len(data) > historyMaxFile || fmt.Sprintf("%x", sha256.Sum256(data)) != entry.digest {
		return "", errors.New("历史文件校验失败")
	}
	return string(data), nil
}
