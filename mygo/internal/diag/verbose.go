package diag

import (
	"sync/atomic"
	"time"
)

var verbosePerf atomic.Bool

// SetVerbosePerf 开关详细性能日志(设置 → 性能与诊断)。
func SetVerbosePerf(on bool) { verbosePerf.Store(on) }

// VerbosePerf 是否记录界面切换、慢帧详情、后台任务等。
func VerbosePerf() bool { return verbosePerf.Load() }

// PerfLog 仅在 VerbosePerf 时写 Info 级日志(带 run id)。
func PerfLog(module, msg string, kv ...any) {
	if !verbosePerf.Load() || CurrentLevel() > LevelInfo {
		return
	}
	write(LevelInfo, module, msg, append([]any{"run", RunID()}, kv...))
}

func PerfFrame(build, gap time.Duration) {
	if !verbosePerf.Load() {
		return
	}
	lv := LevelDebug
	if build >= FrameSlow {
		lv = LevelInfo
	}
	if lv < CurrentLevel() {
		return
	}
	write(lv, "perf", "帧", []any{"run", RunID(), "构建", build, "间隔", gap})
}
