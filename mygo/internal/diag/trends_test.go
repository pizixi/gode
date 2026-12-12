package diag

import (
	"slices"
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

func TestPerformanceSnapshotJSON(t *testing.T) {
	ResetAllMetrics()
	b := PerformanceSnapshotJSON()
	if len(b) < 10 {
		t.Fatal("snapshot too short")
	}
}
