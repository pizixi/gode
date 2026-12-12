package diag

import (
	"testing"
	"time"
)

func TestFrameMetricsIdleAndActive(t *testing.T) {
	ResetFrameMetrics()
	m := FrameMetricsSnapshot()
	if !m.Idle {
		t.Fatal("无帧应空闲")
	}
	for i := 0; i < 30; i++ {
		RecordUIFrame(8*time.Millisecond, 16*time.Millisecond)
	}
	m = FrameMetricsSnapshot()
	if m.Idle || m.Samples < 10 || m.FPS < 30 {
		t.Fatalf("应有活跃帧率: %+v", m)
	}
	time.Sleep(frameIdleGap + 50*time.Millisecond)
	m = FrameMetricsSnapshot()
	if !m.Idle {
		t.Fatal("长时间无帧应回到空闲")
	}
}

func TestFrameMetricsWindowAndThresholds(test *testing.T) {
	ResetFrameMetrics()
	test.Cleanup(ResetFrameMetrics)
	now := time.Now()
	recordFrameTick(frameTick{At: now.Add(-frameWindow - time.Second), Build: time.Second})
	for index := 100; index > 0; index-- {
		recordFrameTick(frameTick{At: now, Build: time.Duration(index) * time.Millisecond, Gap: 20 * time.Millisecond})
	}
	metrics := FrameMetricsSnapshot()
	if metrics.Samples != 100 || metrics.FPS != 50 || metrics.P50 != 50*time.Millisecond || metrics.P95 != 95*time.Millisecond || metrics.P99 != 99*time.Millisecond {
		test.Fatalf("窗口内帧率或分位数有误: %+v", metrics)
	}
	if metrics.Jank167Pct != 84 || metrics.Jank33Pct != 67 || metrics.Jank100Pct != 0 {
		test.Fatalf("卡顿比例只应统计严格超过阈值的帧: %+v", metrics)
	}
}
