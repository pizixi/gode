package app

import (
	"strings"
	"testing"
	"time"
)

func TestHeadCacheBudget(t *testing.T) {
	var cache headCache
	now := time.Now()
	store := func(key string) {
		cache.lookup(key, "head", now)
		cache.finish(key, "head", cache.generation, headEntry{content: strings.Repeat("x", headCacheBytes/2), at: now, ok: true})
	}
	store("a")
	store("b")
	cache.lookup("a", "head", now)
	store("c")
	if !cache.entries["a"].ok || cache.entries["b"].ok || cache.bytes > headCacheBytes {
		t.Fatal("应按访问顺序淘汰基线")
	}
	cache.reset()
	if cache.bytes != 0 || len(cache.used) != 0 {
		t.Fatal("切换仓库应释放预算")
	}
}

func TestHeadCacheRefreshAndProjectSwitch(t *testing.T) {
	var cache headCache
	const key, tip = "src/demo.go", "相同的提交"
	now := time.Unix(100, 0)
	first, start := cache.lookup(key, tip, now)
	if first.ok || !start {
		t.Fatal("首次查找应立即返回空，并申请读取")
	}
	if _, start := cache.lookup(key, tip, now); start {
		t.Fatal("同一文件等待期间不能重复读取")
	}
	generation := cache.generation
	old := headEntry{content: "旧内容", ok: true, at: now}
	if !cache.finish(key, tip, generation, old) {
		t.Fatal("应接收当前项目的首次结果")
	}
	now = now.Add(headCacheTTL + time.Second)
	if entry, start := cache.lookup(key, tip, now); !start || entry != old {
		t.Fatal("过期时应先返回原值并开始后台重读")
	}
	if entry, start := cache.lookup(key, tip, now); start || entry != old {
		t.Fatal("重复绘制应继续使用旧值，不能再开一个刷新任务")
	}
	cache.reset()
	if entry, start := cache.lookup(key, tip, now); !start || entry.ok {
		t.Fatal("切换项目后即使提交哈希和路径相同，也应重新读取")
	}
	if cache.finish(key, tip, generation, old) {
		t.Fatal("不能接受上个项目的迟到结果")
	}
	if entry, start := cache.lookup(key, tip, now); start || entry.ok {
		t.Fatal("迟到结果不能解除当前项目的进行中标记")
	}
	if cache.finish(key, "新提交", cache.generation, old) {
		t.Fatal("读取途中 HEAD 已变不能应用旧提交")
	}
	if entry, start := cache.lookup(key, "新提交", now); !start || entry.ok {
		t.Fatal("新提交应能发起自己的读取")
	}
}

func TestHeadShowWithoutWindowCachesMissingFiles(t *testing.T) {
	now := time.Unix(100, 0)
	app := &App{clock: func() time.Time { return now }}
	reads := 0
	load := func() (string, bool) {
		reads++
		if reads == 1 {
			return "", false
		}
		return "已提交", true
	}
	if _, found := app.headShow("new.go", load); found || reads != 1 {
		t.Fatal("无窗口时第一次调用就应取得未跟踪结果")
	}
	if _, found := app.headShow("new.go", load); found || reads != 1 {
		t.Fatal("未找到也应缓存，不能每帧读取 Git")
	}
	now = now.Add(headCacheTTL + time.Second)
	if text, found := app.headShow("new.go", load); !found || text != "已提交" || reads != 2 {
		t.Fatal("无窗口时过期结果应在同一次调用内更新")
	}
}
