package diag

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

type history[Point any] struct {
	points []Point
	oldest int
}

func newHistory[Point any](limit int) history[Point] {
	return history[Point]{points: make([]Point, 0, limit)}
}

func (buffer *history[Point]) add(point Point) {
	if len(buffer.points) < cap(buffer.points) {
		buffer.points = append(buffer.points, point)
		return
	}
	buffer.points[buffer.oldest] = point
	buffer.oldest = (buffer.oldest + 1) % len(buffer.points)
}

func (buffer *history[Point]) recent(age int) Point {
	count := len(buffer.points)
	if count == 0 {
		var empty Point
		return empty
	}
	index := max(count-1-age, 0)
	return buffer.points[(buffer.oldest+index)%count]
}

func (buffer *history[Point]) snapshot() []Point {
	result := make([]Point, 0, len(buffer.points))
	result = append(result, buffer.points[buffer.oldest:]...)
	return append(result, buffer.points[:buffer.oldest]...)
}

func (buffer *history[Point]) reset() {
	clear(buffer.points)
	buffer.points = buffer.points[:0]
	buffer.oldest = 0
}

// TrendPoint 每 5 秒一次的资源趋势点(内存 / CPU / 协程)。
type TrendPoint struct {
	At         time.Time
	CPU        float64 // 进程 CPU%,100=单核满载
	RSS        uint64  // 常驻内存(字节)
	HeapAlloc  uint64
	Goroutines int
	FrameBuild time.Duration // 窗口内 app.构建界面 平均
}

const trendKeep1h = 720 // 1 小时 @ 5s

var (
	trendMu      sync.Mutex
	trendPts     = newHistory[TrendPoint](trendKeep1h)
	firstFrameAt time.Time
	firstFrameMu sync.Mutex
	bootStarted  time.Time
)

// MarkFirstFrame 在首帧呈现后调用,供启动耗时展示。
func MarkFirstFrame() {
	firstFrameMu.Lock()
	if firstFrameAt.IsZero() {
		firstFrameAt = time.Now()
	}
	firstFrameMu.Unlock()
}

// SetBootStarted 由 Init 写入启动时刻。
func SetBootStarted(t time.Time) { bootStarted = t }

// BootMetrics 返回冷启动到首帧耗时。
func BootMetrics() (coldStart time.Duration, ok bool) {
	if bootStarted.IsZero() {
		return 0, false
	}
	firstFrameMu.Lock()
	ff := firstFrameAt
	firstFrameMu.Unlock()
	if ff.IsZero() {
		return time.Since(bootStarted), true
	}
	return ff.Sub(bootStarted), true
}

func recordTrend(sample Sample) {
	var avgBuild time.Duration
	statsMu.Lock()
	if build := stats["app.构建界面"]; build != nil {
		avgBuild = build.Mean()
	}
	statsMu.Unlock()
	trendMu.Lock()
	trendPts.add(TrendPoint{
		At:         sample.At,
		CPU:        sample.CPU,
		RSS:        sample.RSS,
		HeapAlloc:  sample.HeapAlloc,
		Goroutines: sample.Goroutines,
		FrameBuild: avgBuild,
	})
	trendMu.Unlock()
}

// Trends 返回趋势点副本(最旧在前)。window 为 0 表示全部(最多 1 小时)。
func Trends(window time.Duration) []TrendPoint {
	trendMu.Lock()
	points := trendPts.snapshot()
	trendMu.Unlock()
	if window <= 0 {
		return points
	}
	cut := time.Now().Add(-window)
	for len(points) > 0 && points[0].At.Before(cut) {
		points = points[1:]
	}
	return points
}

// ChartData 是趋势图序列。
type ChartData struct {
	Labels []string
	CPU    []float64
	RSS    []float64
	Heap   []float64
}

// ChartSeries 按范围返回 CPU / RSS / 堆(5 分钟用 1s 采样,更长用 5s 趋势)。
func ChartSeries(window time.Duration) ChartData {
	allocate := func(count int) ChartData {
		return ChartData{
			Labels: make([]string, count),
			CPU:    make([]float64, count),
			RSS:    make([]float64, count),
			Heap:   make([]float64, count),
		}
	}
	if window <= 5*time.Minute+time.Second {
		points := Samples()
		data := allocate(len(points))
		for index, point := range points {
			data.Labels[index] = point.At.Format("15:04:05")
			data.CPU[index] = point.CPU
			data.RSS[index] = float64(point.RSS)
			data.Heap[index] = float64(point.HeapAlloc)
		}
		return data
	}
	points := Trends(window)
	data := allocate(len(points))
	for index, point := range points {
		data.Labels[index] = point.At.Format("15:04")
		data.CPU[index] = point.CPU
		data.RSS[index] = float64(point.RSS)
		data.Heap[index] = float64(point.HeapAlloc)
	}
	return data
}

func ChartUpdatedAt(window time.Duration) time.Time {
	if window <= 5*time.Minute+time.Second {
		return LatestSample().At
	}
	trendMu.Lock()
	defer trendMu.Unlock()
	return trendPts.recent(0).At
}

// PerformanceSnapshotJSON 供诊断包附带的性能快照。
func PerformanceSnapshotJSON() []byte {
	fm := FrameMetricsSnapshot()
	cold, _ := BootMetrics()
	top := Stats()
	if len(top) > 20 {
		top = top[:20]
	}
	trendMu.Lock()
	count := len(trendPts.points)
	trendMu.Unlock()
	snap := map[string]any{
		"frames":      fm,
		"coldStartMs": cold.Milliseconds(),
		"trendCount":  count,
		"statsTop":    top,
		"counters":    Counters(),
		"cpuNow":      LatestSample().CPU,
	}
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return []byte("{}")
	}
	return b
}

// ResetTrends 清空趋势(测试与重置)。
func ResetTrends() {
	trendMu.Lock()
	trendPts.reset()
	trendMu.Unlock()
}

// FormatCPU 格式化为一位小数的百分比。
func FormatCPU(p float64) string {
	if p <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", p)
}

// LogViewLine 是日志查看器的一行。
type LogViewLine struct {
	Text  string
	Level Level
	Mod   string
}

func logTailBytes(file *os.File, limit int) ([]byte, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size()
	for window := int64(16 << 10); ; window *= 2 {
		length := min(window, size, MaxLogBytes)
		data := make([]byte, length)
		if _, err := file.ReadAt(data, size-length); err != nil {
			return nil, err
		}
		data = bytes.TrimSuffix(data, []byte{'\n'})
		end := len(data)
		for remaining := limit; remaining > 0; remaining-- {
			start := bytes.LastIndexByte(data[:end], '\n')
			if start < 0 {
				break
			}
			if remaining == 1 {
				return data[start+1:], nil
			}
			end = start
		}
		if length == size {
			return data, nil
		}
		if length == MaxLogBytes {
			_, complete, _ := bytes.Cut(data, []byte{'\n'})
			return complete, nil
		}
	}
}

// ReadLogLines 从日志文件末尾读最多 maxLines 行,并按级别 / 模块 / 搜索过滤。
func ReadLogLines(maxLines int, lvl Level, modFilter, search string) ([]LogViewLine, error) {
	if maxLines <= 0 {
		return nil, nil
	}
	defer SpanSlow("diag", "读取日志尾部", 100*time.Millisecond)()
	file, err := os.Open(LogPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer file.Close()
	data, err := logTailBytes(file, maxLines)
	if err != nil {
		return nil, err
	}
	lines := make([]LogViewLine, 0, min(maxLines, 300))
	for raw := range bytes.Lines(data) {
		text := string(bytes.TrimRight(raw, "\r\n"))
		if text != "" {
			level, module := parseLogMeta(text)
			lines = append(lines, LogViewLine{Text: text, Level: level, Mod: module})
		}
	}
	return FilterLogLines(lines, lvl, modFilter, search), nil
}

func FilterLogLines(lines []LogViewLine, level Level, module, search string) []LogViewLine {
	if level == LevelDebug && module == "" && search == "" {
		return lines
	}
	search = strings.ToLower(search)
	result := make([]LogViewLine, 0, len(lines))
	for _, line := range lines {
		if line.Level < level || module != "" && !strings.Contains(line.Mod, module) {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(line.Text), search) {
			continue
		}
		result = append(result, line)
	}
	return result
}

func parseLogMeta(line string) (Level, string) {
	parts := strings.SplitN(line, " ", 4)
	if len(parts) < 3 {
		return LevelDebug, ""
	}
	lv := ParseLevel(strings.TrimSpace(parts[2]), LevelInfo)
	mod := ""
	if i := strings.Index(line, "["); i >= 0 {
		if j := strings.Index(line[i:], "]"); j > 0 {
			mod = line[i+1 : i+j]
		}
	}
	return lv, mod
}
