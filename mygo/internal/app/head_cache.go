package app

import (
	"time"

	"gode/internal/diag"
)

// HEAD 版本内容缓存。
//
// 编辑器行号竖条(syncDiffBase)与迷你地图每帧都要读文件在 HEAD 的内容,原先每次都起一个
// `git show` 子进程:对未跟踪文件还会反复失败(日志里 1 分钟内上千条「git 失败 show HEAD:…」),
// 并且全部发生在界面线程。这里把结果(含「HEAD 里没有这个文件」)缓存起来:
//   - HEAD 提交变了(提交 / 切分支 / 回退 / 拉取后仓库状态刷新,最新提交哈希变化)就整体作废;
//   - 切项目 / 切活动仓库 / 换文件系统时清空;
//   - 再加一个 TTL 兜底,多根时非活动仓库的 HEAD 变化也会在 TTL 内被发现。
const (
	headCacheTTL   = 10 * time.Second
	headCacheMax   = 256
	headCacheBytes = 16 << 20
)

type headEntry struct {
	content string
	ok      bool
	at      time.Time
}

type headCache struct {
	generation uint64
	tip        string
	entries    map[string]headEntry
	pending    map[string]bool
	used       map[string]uint64
	stamp      uint64
	bytes      int
}

func (h *headCache) lookup(key, tip string, now time.Time) (headEntry, bool) {
	if h.tip != tip {
		h.reset()
		h.tip = tip
	}
	entry, found := h.entries[key]
	if found {
		h.stamp++
		h.used[key] = h.stamp
	}
	if found && now.Sub(entry.at) <= headCacheTTL || h.pending[key] {
		return entry, false
	}
	if h.pending == nil {
		h.pending = make(map[string]bool)
	}
	h.pending[key] = true
	return entry, true
}

func (h *headCache) finish(key, tip string, generation uint64, entry headEntry) bool {
	if h.generation != generation || !h.pending[key] {
		return false
	}
	if h.tip != tip {
		h.reset()
		h.tip = tip
		return false
	}
	delete(h.pending, key)
	if h.entries == nil {
		h.entries = make(map[string]headEntry)
		h.used = make(map[string]uint64)
	}
	if len(entry.content) > headCacheBytes {
		entry.content, entry.ok = "", false
	}
	h.bytes += len(entry.content) - len(h.entries[key].content)
	h.entries[key] = entry
	h.stamp++
	h.used[key] = h.stamp
	for len(h.entries) > headCacheMax || h.bytes > headCacheBytes {
		oldest := key
		for k, stamp := range h.used {
			if stamp < h.used[oldest] {
				oldest = k
			}
		}
		h.bytes -= len(h.entries[oldest].content)
		delete(h.entries, oldest)
		delete(h.used, oldest)
	}
	return true
}

// reset 清空(切项目 / 切仓库 / 换文件系统)。
func (h *headCache) reset() {
	h.generation++
	h.tip, h.entries, h.pending = "", nil, nil
	h.bytes, h.used = 0, nil
}

// headTip 活动仓库当前已知的最新提交哈希;仓库状态还没读完时为空。
func (a *App) headTip() string {
	if a.sc.loaded && len(a.sc.log) > 0 {
		return a.sc.log[0].Hash
	}
	return ""
}

// headShow 带缓存地读取「某仓库里某文件在 HEAD 的内容」。key 用文件树路径(多根时全局唯一),
// 真正的读取交给 load(会起 git 子进程,只能用闭包捕获的值,不能碰 App 状态)。
// 有窗口时首次不等 Git，过期时先用原结果；无窗口时 a.bg 同步完成读取。
func (a *App) headShow(key string, load func() (string, bool)) (string, bool) {
	cache := &a.headC
	entry, start := cache.lookup(key, a.headTip(), a.now())
	if !start {
		return entry.content, entry.ok
	}
	generation, previous := cache.generation, entry.content
	// 首次拿到 HEAD 时也可复用标签的磁盘原文。只捕获不可变字符串，在后台比较。
	if !entry.ok && a.ide != nil {
		if tab := a.ide.tabByPath(key); tab != nil {
			previous = tab.saved
		}
	}
	a.bg("读取 Git 基线", func() func() {
		defer diag.SpanSlow("vcs", "读取 Git 基线", 200*time.Millisecond, "path", key)()
		content, ok := load()
		if !ok {
			content = ""
		} else if content == previous {
			content = previous
		}
		return func() {
			if cache.finish(key, a.headTip(), generation, headEntry{content: content, ok: ok, at: a.now()}) {
				a.frameSoon()
			}
		}
	})
	entry = cache.entries[key]
	return entry.content, entry.ok
}
