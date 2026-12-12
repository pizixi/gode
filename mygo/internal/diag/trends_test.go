package diag

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSampleHistory(test *testing.T) {
	buffer := newHistory[int](3)
	if buffer.recent(0) != 0 || len(buffer.snapshot()) != 0 {
		test.Fatal("空采样不应产生数据")
	}
	buffer.add(1)
	buffer.add(2)
	if buffer.recent(29) != 1 || buffer.recent(0) != 2 {
		test.Fatal("样本不足时应对照最早的记录")
	}
	before := buffer.snapshot()
	for value := 3; value <= 8; value++ {
		buffer.add(value)
	}
	if !slices.Equal(before, []int{1, 2}) || !slices.Equal(buffer.snapshot(), []int{6, 7, 8}) || buffer.recent(1) != 7 {
		test.Fatal("循环覆盖后历史顺序有误或旧快照被改写")
	}
}

func TestTrendReusesSample(test *testing.T) {
	ResetTrends()
	test.Cleanup(ResetTrends)
	now := time.Now()
	recordTrend(Sample{At: now.Add(-time.Minute)})
	recordTrend(Sample{At: now, CPU: 15.5, RSS: 123, HeapAlloc: 54, Goroutines: 10})
	points := Trends(30 * time.Second)
	if len(points) != 1 || points[0].At != now || points[0].CPU != 15.5 || points[0].RSS != 123 || points[0].HeapAlloc != 54 || points[0].Goroutines != 10 {
		test.Fatalf("趋势记录未沿用原始采样: %+v", points)
	}
}

func TestReadLogLinesFilter(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GODE_HOME", dir)
	openLog(LogPath())
	t.Cleanup(CloseLog)
	L("alpha").Info("可见")
	L("beta").Debug("隐藏")
	L("alpha").Warn("警告行")
	got, err := ReadLogLines(50, LevelInfo, "alpha", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 lines, got %d", len(got))
	}
}

func TestReadLogLinesTail(test *testing.T) {
	setup(test)
	CloseLog()
	const prefix = "2026-01-02 03:04:05.006 "
	long := prefix + "INFO  [app] " + strings.Repeat("长行", 5000)
	last := prefix + "WARN  [demo] Hello"
	for _, ending := range []string{"", "\n", "\r\n"} {
		text := strings.Repeat("旧记录\n", 8000) + long + "\r\n" + last + ending
		if err := os.WriteFile(LogPath(), []byte(text), 0o600); err != nil {
			test.Fatal(err)
		}
		lines, err := ReadLogLines(2, LevelDebug, "", "")
		if err != nil || len(lines) != 2 || lines[0].Text != long || lines[1].Text != last {
			test.Fatalf("跨块读取或末尾换行 %q 处理错误: %d 行，%v", ending, len(lines), err)
		}
		matches := FilterLogLines(lines, LevelWarn, "demo", "HELLO")
		if len(matches) != 1 || matches[0].Text != last || lines[0].Text != long {
			test.Fatal("筛选不应改写原始日志")
		}
	}
	if lines, err := ReadLogLines(0, LevelInfo, "", ""); err != nil || len(lines) != 0 {
		test.Fatal("读取零行时应返回空结果")
	}
}

func TestPerformanceSnapshotJSON(t *testing.T) {
	ResetAllMetrics()
	b := PerformanceSnapshotJSON()
	if len(b) < 10 {
		t.Fatal("snapshot too short")
	}
}
