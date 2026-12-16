package term

import (
	"runtime"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

func text(s *Screen) string {
	var b strings.Builder
	for _, l := range s.Lines {
		for _, r := range l {
			b.WriteString(r.Text)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func waitFor(t *testing.T, tm *Term, want string) *Screen {
	t.Helper()
	return waitForText(t, tm, want, 8*time.Second)
}

func waitForText(t *testing.T, tm *Term, want string, timeout time.Duration) *Screen {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		s := tm.Snapshot(100)
		frame := text(s)
		if strings.Contains(frame, want) {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待 %q 超时，最后画面：\n%s", want, frame)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func waitForExit(test *testing.T, terminal *Term) string {
	test.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if exited, detail := terminal.Exited(); exited {
			return detail
		}
		time.Sleep(20 * time.Millisecond)
	}
	test.Fatal("shell 没有退出")
	return ""
}

func start(t *testing.T) *Term {
	t.Helper()
	return startIn(t, t.TempDir())
}

func startIn(t *testing.T, dir string) *Term {
	t.Helper()
	options := Options{Shell: "/bin/sh", Cwd: dir, Cols: 60, Rows: 10}
	if runtime.GOOS == "windows" {
		options.Shell = DefaultShell()
		options.ShellArgs = []string{"-NoProfile", "-NoLogo"}
		options.Cols = 150
	}
	tm, err := Start(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tm.Close)
	if runtime.GOOS == "windows" {
		// 并行编译时 PowerShell 冷启动较慢。等提示符出现后才开始计命令耗时。
		waitForText(t, tm, ">", 20*time.Second)
	}
	return tm
}

func sendCommand(tm *Term, sh, powershell string) {
	if runtime.GOOS == "windows" {
		tm.SendText(powershell)
	} else {
		tm.SendText(sh)
	}
	tm.SendKey(uv.KeyEnter, "", 0)
}

// 输入命令、读到输出、颜色与退出码都正确。
func TestTermRunsCommands(t *testing.T) {
	tm := start(t)
	sendCommand(tm, "printf 'hel\\033[31mlo\\033[0m wor%s' ld", "[Console]::WriteLine(('hel'+[char]27+'[31mlo'+[char]27+'[0m wor'+'ld'))")
	s := waitFor(t, tm, "hello world")
	var red bool
	for _, l := range s.Lines {
		for _, r := range l {
			if r.Text == "lo" && r.Fg.Kind == 1 && r.Fg.Idx == 1 {
				red = true
			}
		}
	}
	if !red {
		t.Fatalf("没有红色的 lo 段:%+v", s.Lines)
	}

	tm.SendText("exit 3")
	tm.SendKey(uv.KeyEnter, "", 0)
	if detail := waitForExit(t, tm); detail != "进程已结束(退出码 3)" {
		t.Fatalf("退出说明 %q", detail)
	}
}

// 工作目录、Ctrl-C 中断、改大小后 stty 能读到新尺寸。
func TestTermCwdResizeInterrupt(t *testing.T) {
	dir := t.TempDir()
	tm := startIn(t, dir)
	sendCommand(tm, "pwd -P", "(Get-Location).Path")
	clean := strings.TrimPrefix(dir, "/private")
	waitFor(t, tm, clean[max(0, len(clean)-12):])

	tm.Resize(100, 20)
	sendCommand(tm, "stty size", "[Console]::WindowHeight.ToString()+' '+[Console]::WindowWidth")
	waitFor(t, tm, "20 100")
	if c, r := tm.Size(); c != 100 || r != 20 {
		t.Fatalf("大小 %d×%d", c, r)
	}

	sendCommand(tm, "sleep 30", "Start-Sleep 30")
	time.Sleep(300 * time.Millisecond)
	tm.Interrupt()
	time.Sleep(150 * time.Millisecond)
	sendCommand(tm, "echo after-''int", "'after-'+'int'")
	waitFor(t, tm, "after-int")
}

// 关闭后进程组被结束,可重复关闭。
func TestTermClose(t *testing.T) {
	tm := start(t)
	sendCommand(tm, "sleep 60", "Start-Sleep 60")
	time.Sleep(200 * time.Millisecond)
	tm.Close()
	tm.Close()
	waitForExit(t, tm)
}

// 画面没变化时快照复用同一个对象。
func TestSnapshotCached(t *testing.T) {
	tm := start(t)
	time.Sleep(300 * time.Millisecond)
	a := tm.Snapshot(50)
	b := tm.Snapshot(50)
	if a != b {
		t.Fatal("画面没变,快照应复用")
	}
}

// 反色(SGR 7)要带 Reverse 标记,渲染按「前景↔背景」交换,不能被模拟器吞掉。
func TestReverseVideoRuns(t *testing.T) {
	tm := start(t)
	sendCommand(tm, "printf 'a\\033[7mREV\\033[0mb ok%s' x", "[Console]::WriteLine(('a'+[char]27+'[7mREV'+[char]27+'[0mb ok'+'x'))")
	s := waitFor(t, tm, "okx")
	found := false
	for _, l := range s.Lines {
		for _, r := range l {
			t.Logf("run %q fg=%+v bg=%+v rev=%v", r.Text, r.Fg, r.Bg, r.Reverse)
			if r.Text == "REV" {
				found = true
				// 系统 ConPTY 会将默认色的反色指令展开为黑字白底。
				expanded := runtime.GOOS == "windows" && r.Fg == (Color{Kind: 1, Idx: 0}) && r.Bg == (Color{Kind: 1, Idx: 7})
				if !r.Reverse && !expanded {
					t.Fatalf("REV 段没有 Reverse 标记:%+v", r)
				}
			}
		}
	}
	if !found {
		t.Fatal("没有独立的 REV 样式段")
	}
	raw := NewPreview(20, 2, "a\x1b[7mREV\x1b[0mb").Snapshot(0).Lines[0]
	if len(raw) != 3 || raw[1].Text != "REV" || !raw[1].Reverse {
		t.Fatal("仿真器应保留原始反色属性", raw)
	}
}
