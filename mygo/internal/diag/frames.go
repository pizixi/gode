package diag

import (
	"slices"
	"sync"
	"time"
)

// 帧指标只看最近 frameWindow;超过 frameIdleGap 没有新帧视为空闲。
const (
	frameRingN   = 512
	frameWindow  = 5 * time.Second
	frameIdleGap = 1200 * time.Millisecond
	ms167        = 167 * time.Microsecond * 100 // 16.7ms
	ms33         = 33 * time.Millisecond
	ms100        = 100 * time.Millisecond
)

type frameTick struct {
	At    time.Time
	Build time.Duration
	Gap   time.Duration // 与上一帧的间隔;首帧为 0
}

var (
	frameMu  sync.Mutex
	frameBuf = newHistory[frameTick](frameRingN)
)

// RecordFrame 兼容 stderr 解析:记入总帧耗时(含 present)。
func RecordFrame(d time.Duration) { recordFrameTick(frameTick{At: time.Now(), Build: d, Gap: 0}) }

// RecordUIFrame 在每次 View 构建结束调用:build=构建耗时,gap=距上次 View 的间隔。
func RecordUIFrame(build, gap time.Duration) {
	recordFrameTick(frameTick{At: time.Now(), Build: build, Gap: gap})
	PerfFrame(build, gap)
}

func recordFrameTick(t frameTick) {
	frameMu.Lock()
	frameBuf.add(t)
	frameMu.Unlock()
}

// FrameMetrics 是帧与卡顿的只读快照。
type FrameMetrics struct {
	Idle       bool
	Samples    int
	FPS        float64
	P50        time.Duration
	P95        time.Duration
	P99        time.Duration
	Jank167Pct float64
	Jank33Pct  float64
	Jank100Pct float64
}

// FrameMetricsSnapshot 返回最近窗口内的帧指标。
func FrameMetricsSnapshot() FrameMetrics {
	builds := make([]time.Duration, 0, frameRingN)
	var elapsed time.Duration
	var gaps int
	now := time.Now()
	cut := now.Add(-frameWindow)
	frameMu.Lock()
	if now.Sub(frameBuf.recent(0).At) <= frameIdleGap {
		for age := 0; age < len(frameBuf.points); age++ {
			tick := frameBuf.recent(age)
			if tick.At.Before(cut) {
				break
			}
			builds = append(builds, tick.Build)
			if tick.Gap > 0 {
				elapsed += tick.Gap
				gaps++
			}
		}
	}
	frameMu.Unlock()
	count := len(builds)
	if count == 0 {
		return FrameMetrics{Idle: true}
	}
	slices.Sort(builds)
	percentile := func(percent int) time.Duration {
		return builds[(count*percent-1)/100]
	}
	jank := func(threshold time.Duration) float64 {
		first, _ := slices.BinarySearch(builds, threshold+time.Nanosecond)
		return 100 * float64(count-first) / float64(count)
	}
	result := FrameMetrics{
		Samples:    count,
		P50:        percentile(50),
		P95:        percentile(95),
		P99:        percentile(99),
		Jank167Pct: jank(ms167),
		Jank33Pct:  jank(ms33),
		Jank100Pct: jank(ms100),
	}
	if elapsed > 0 {
		result.FPS = float64(gaps) / elapsed.Seconds()
	}
	return result
}

// ResetFrameMetrics 清空帧环形缓冲(测试与「重置统计」)。
func ResetFrameMetrics() {
	frameMu.Lock()
	frameBuf.reset()
	frameMu.Unlock()
}
