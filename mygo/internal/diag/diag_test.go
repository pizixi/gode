package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 每个测试用独立的数据目录,并把日志接到该目录。
func setup(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GODE_HOME", dir)
	SetLevel(LevelDebug)
	openLog(LogPath())
	t.Cleanup(CloseLog)
	ResetStats()
	markerMu.Lock() // 运行标记的状态是包级的:上一个测试的 CleanExit 不能漏到下一个测试里
	exitAt, startedAt = time.Time{}, time.Now()
	markerMu.Unlock()
	return dir
}

func readLog(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(LogPath())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestHomeOverride(t *testing.T) {
	parent := t.TempDir()
	t.Setenv("USERPROFILE", parent)
	t.Setenv("HOME", parent)
	t.Setenv("MINI_HOME", "")
	t.Setenv("GODE_HOME", "")
	if got := LogPath(); got != filepath.Join(parent, ".gode", "logs", "gode.log") {
		t.Fatalf("默认日志路径有误: %s", got)
	}
	legacy := filepath.Join(parent, "legacy")
	t.Setenv("MINI_HOME", legacy)
	if got := Home(); got != legacy {
		t.Fatalf("应兼容旧目录覆盖: %s", got)
	}
	custom := filepath.Join(parent, "custom")
	t.Setenv("GODE_HOME", custom)
	if got := Home(); got != custom {
		t.Fatalf("GODE_HOME 应优先: %s", got)
	}
}

func TestLogLineFormat(t *testing.T) {
	setup(t)
	L("demo").Info("你好", "k", "a b", "n", 3)
	got := readLog(t)
	if !strings.Contains(got, `INFO  [demo] 你好 k="a b" n=3`) {
		t.Fatalf("日志格式不对: %q", got)
	}
}

func TestLevelFilter(t *testing.T) {
	setup(t)
	SetLevel(LevelWarn)
	L("x").Info("不该出现")
	L("x").Warn("应当出现")
	got := readLog(t)
	if strings.Contains(got, "不该出现") || !strings.Contains(got, "应当出现") {
		t.Fatalf("级别过滤失效: %q", got)
	}
}

func TestBadKey(t *testing.T) {
	if got := string(appendFields(nil, []any{"a", 1, "orphan"})); got != "a=1 !BADKEY=orphan" {
		t.Fatal(got)
	}
}

func TestLogFieldsAndTail(test *testing.T) {
	setup(test)
	L("demo").Info("完成", "路径", "a=b\r\n", "耗时", 1234*time.Microsecond, "空", "", "成功", true, "数量", int64(-2))
	lines := Tail()
	last := lines[len(lines)-1]
	if !strings.HasSuffix(last, `完成 路径="a=b\r\n" 耗时=1.23ms 空="" 成功=true 数量=-2`) || readLog(test) != last+"\n" {
		test.Fatalf("日志文件与内存尾部格式不符: %q", last)
	}
}

func TestFrameLogAfterIdle(test *testing.T) {
	setup(test)
	previous := VerbosePerf()
	defer SetVerbosePerf(previous)
	SetLevel(LevelInfo)
	defer SetLevel(LevelDebug)
	SetVerbosePerf(false)
	PerfFrame(time.Millisecond, time.Second)
	SetVerbosePerf(true)
	PerfFrame(time.Millisecond, time.Second)
	if got := readLog(test); got != "" {
		test.Fatalf("空闲间隔不应记录为慢帧: %q", got)
	}
	PerfFrame(FrameSlow, time.Second)
	if !strings.Contains(readLog(test), "INFO  [perf] 帧") {
		test.Fatal("详细性能日志缺少慢构建")
	}
}

func TestStderrLineLimit(test *testing.T) {
	var lines stderrLines
	var got []string
	emit := func(line string) { got = append(got, line) }
	lines.consume([]byte("跨"), emit)
	lines.consume([]byte("块\n\nabc"), emit)
	lines.consume([]byte(strings.Repeat("x", stderrLineLimit)), emit)
	lines.consume([]byte("忽略"), emit)
	lines.consume([]byte("余下内容\n下一行\n"), emit)
	if len(got) != 3 || got[0] != "跨块" || got[1] != "abc"+strings.Repeat("x", stderrLineLimit-3)+"…（已截断）" || got[2] != "下一行" {
		test.Fatalf("标准错误分行或截断有误，共 %d 行", len(got))
	}
}

func TestChangingLogReleasesPreviousFile(test *testing.T) {
	dir := setup(test)
	old := logFile.f
	openLog(filepath.Join(dir, "new.log"))
	if _, err := old.Stat(); err == nil {
		test.Fatal("切换日志后旧文件仍然打开")
	}
	current := logFile.f
	CloseLog()
	CloseLog()
	if _, err := current.Stat(); err == nil {
		test.Fatal("关闭日志后文件仍然打开")
	}
}

func TestRotation(t *testing.T) {
	dir := t.TempDir()
	r, err := openRotator(filepath.Join(dir, "t.log"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.close)
	chunk := []byte(strings.Repeat("x", 1<<20) + "\n")
	for i := 0; i < 40; i++ {
		_, _ = r.Write(chunk)
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != LogFiles {
		t.Fatalf("应保留 %d 份,实际 %d", LogFiles, len(ents))
	}
}

func TestSpanSlowWarns(t *testing.T) {
	setup(t)
	end := SpanSlow("perf", "sleepy", 5*time.Millisecond, "id", 1)
	time.Sleep(15 * time.Millisecond)
	end()
	if !strings.Contains(readLog(t), "WARN  [perf] 慢操作 sleepy") {
		t.Fatal("慢操作没有记 WARN")
	}
	var found bool
	for _, s := range Stats() {
		if s.Name == "perf.sleepy" && s.Count == 1 && s.Slow == 1 && s.P95() >= 15*time.Millisecond {
			found = true
		}
	}
	if !found {
		t.Fatalf("统计不对: %+v", Stats())
	}
}

func TestCrumbsRing(t *testing.T) {
	for i := 0; i < 100; i++ {
		Crumb("step %d", i)
	}
	c := Crumbs()
	if len(c) != 64 || !strings.HasSuffix(c[63], "step 99") {
		t.Fatalf("面包屑环不对: %d %v", len(c), c[len(c)-1])
	}
}

func TestRecoverWritesCrash(t *testing.T) {
	setup(t)
	func() {
		defer Recover("test.where")
		panic("炸了")
	}()
	ents, _ := os.ReadDir(CrashDir())
	if len(ents) != 1 || !strings.Contains(ents[0].Name(), "panic") {
		t.Fatalf("没有崩溃记录: %v", ents)
	}
	b, _ := os.ReadFile(filepath.Join(CrashDir(), ents[0].Name()))
	if !strings.Contains(string(b), "炸了") || !strings.Contains(string(b), "test.where") || !strings.Contains(string(b), "goroutine") {
		t.Fatalf("记录内容不全: %s", b)
	}
}

func TestGuard(t *testing.T) {
	setup(t)
	if Guard("g", func() { panic("x") }) {
		t.Fatal("应返回 false")
	}
	if !Guard("g", func() {}) {
		t.Fatal("应返回 true")
	}
}

func TestStaleMarker(t *testing.T) {
	setup(t)
	_ = os.MkdirAll(RunDir(), 0o755)
	// 一个不存在的 pid(足够大)
	_ = os.WriteFile(filepath.Join(RunDir(), "99999999.json"), []byte(`{"pid":99999999,"started":"s","heartbeat":"h"}`), 0o644)
	if n := ScanStale(); n != 1 {
		t.Fatalf("应补记 1 条,实际 %d", n)
	}
	ents, _ := os.ReadDir(CrashDir())
	if len(ents) != 1 || !strings.Contains(ents[0].Name(), "unclean-exit") {
		t.Fatalf("记录不对: %v", ents)
	}
	if n := ScanStale(); n != 0 {
		t.Fatal("标记应已清除")
	}
}

func TestCleanExitRemovesMarker(t *testing.T) {
	setup(t)
	writeMarker(time.Now())
	if _, err := os.Stat(markerPath(os.Getpid())); err != nil {
		t.Fatal(err)
	}
	CleanExit("test")
	if _, err := os.Stat(markerPath(os.Getpid())); !os.IsNotExist(err) {
		t.Fatal("标记应被删除")
	}
}

func markerExists() bool {
	_, err := os.Stat(markerPath(os.Getpid()))
	return err == nil
}

// 回归:CleanExit 之后心跳曾在 5 秒内把标记写回来,正常退出(收尾稍慢时)下次启动被补记成「异常退出」。
// 现在宽限期内心跳不写;过了宽限期进程还活着(退出被取消 / 窗口关了进程还在),心跳恢复标记,真崩溃仍能被识别。
func TestHeartbeatPausedAfterCleanExit(t *testing.T) {
	setup(t)
	heartbeatTick(time.Now()) // 正常运行:写标记
	if !markerExists() {
		t.Fatal("正常运行时心跳应写标记")
	}
	CleanExit("test")
	markerMu.Lock()
	at := exitAt
	markerMu.Unlock()
	heartbeatTick(at.Add(5 * time.Second))
	if markerExists() {
		t.Fatal("正常退出后的宽限期内,心跳不能把标记写回来")
	}
	heartbeatTick(at.Add(exitGrace + time.Second))
	if !markerExists() {
		t.Fatal("超过宽限期进程仍在运行,心跳应恢复标记")
	}
	markerMu.Lock()
	rearmed := exitAt.IsZero()
	markerMu.Unlock()
	if !rearmed {
		t.Fatal("恢复标记后应回到「正常运行中」")
	}
}

func TestRearmAfterCanceledQuit(t *testing.T) {
	setup(t)
	Rearm("没有退出过") // 没走过 CleanExit:什么也不做
	if markerExists() {
		t.Fatal("没有 CleanExit 时 Rearm 不应写标记")
	}
	CleanExit("test")
	Rearm("取消退出")
	if !markerExists() {
		t.Fatal("取消退出后应立即恢复标记")
	}
	heartbeatTick(time.Now()) // 已恢复:心跳照常写
	if !markerExists() {
		t.Fatal("恢复后心跳应照常刷新标记")
	}
}

func TestParseFrameLine(t *testing.T) {
	setup(t)
	line := "mygo: frame 412 took 40.3 ms: build 3.1 (2 passes), layout 1.2, paint 0.8, present 35.0"
	if !ParseFrameLine(line) {
		t.Fatal("应能解析")
	}
	if ParseFrameLine("something else") {
		t.Fatal("不该解析")
	}
	if !strings.Contains(readLog(t), "慢帧") {
		t.Fatal("40ms 的帧应记慢帧 WARN")
	}
}

func TestWatchdogDetectsStall(t *testing.T) {
	setup(t)
	release := make(chan struct{})
	first := true
	Watchdog(func(done func()) {
		if first {
			first = false
			<-release // 模拟主线程卡住
		}
		done()
	}, 200*time.Millisecond, 400*time.Millisecond)
	time.Sleep(1300 * time.Millisecond)
	close(release)
	time.Sleep(300 * time.Millisecond)
	log := readLog(t)
	if !strings.Contains(log, "主线程停滞") || !strings.Contains(log, "已保存全部 goroutine 栈") || !strings.Contains(log, "主线程恢复响应") {
		t.Fatalf("看门狗日志不全:\n%s", log)
	}
}
