package term

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
	"gode/internal/diag"
)

func displayTerminal(t *testing.T) *Term {
	t.Helper()
	terminal := &Term{em: vt.NewSafeEmulator(24, 2), cols: 24, rows: 2}
	terminal.installDisplayModes(nil)
	t.Cleanup(terminal.closeReplies)
	return terminal
}

func TestSynchronizedOutputHoldsCompleteFrame(t *testing.T) {
	terminal := displayTerminal(t)
	output := oscTitleStream{terminal: terminal}
	output.write([]byte("历史\r\n上一行\r\n旧画面"))
	before := terminal.Snapshot(1)
	output.write([]byte("\x1b[?20"))
	output.write([]byte("26h\x1b[?25l\x1b[H\x1b[2J半帧"))
	deadline := terminal.frozen.screen.SyncUntil
	first := deadline.Add(-time.Millisecond)
	held := terminal.snapshotAt(1, first)
	if text(held) != text(before) || held.CursorX != before.CursorX || held.CursorY != before.CursorY || held.CursorHidden || held.ScreenTop != before.ScreenTop {
		t.Fatalf("同步期间应保持完整网格、历史和光标，得到 %q %+v", text(held), held)
	}
	if terminal.snapshotAt(1, first) != held {
		t.Fatal("同步期间应复用同一画面")
	}
	if live := terminal.snapshotAt(0, deadline); !strings.Contains(text(live), "半帧") || !live.CursorHidden || !live.SyncUntil.IsZero() || live.Ver == held.Ver {
		t.Fatalf("超时后应释放冻结并显示当前画面，得到 %q %+v", text(live), live)
	}
	output.write([]byte(ansi.SetModeSynchronizedOutput + "-继续" + ansi.ResetModeSynchronizedOutput + "-完成"))
	if live := terminal.Snapshot(0); !strings.Contains(text(live), "半帧-继续-完成") || !live.SyncUntil.IsZero() {
		t.Fatalf("同一批内的结束标记应直接提交完整输出，得到 %q", text(live))
	}
}

func TestTerminalDisplayModesReplyAndAlternateScroll(t *testing.T) {
	terminal := displayTerminal(t)
	output := oscTitleStream{terminal: terminal}
	go func() {
		defer diag.Recover("term.testDisplayModes")
		defer terminal.closeReplies()
		output.write([]byte(ansi.RequestModeSynchronizedOutput + ansi.SetModeSynchronizedOutput + ansi.RequestModeSynchronizedOutput + "\x1bc" + ansi.RequestModeSynchronizedOutput))
		output.write([]byte("\x1b[?1049h\x1b[?1007$p\x1b[?1h"))
		terminal.ScrollAlternate(-1)
		output.write([]byte("\x1b[?1007l\x1b[?1007$p"))
		terminal.ScrollAlternate(1)
		output.write([]byte("\x1b[?1049l"))
	}()
	reply, err := io.ReadAll(terminal.em)
	want := "\x1b[?2026;2$y\x1b[?2026;1$y\x1b[?2026;2$y\x1b[?1007;1$y\x1bOA\x1b[?1007;2$y"
	if err != nil || string(reply) != want {
		t.Fatalf("同步查询、重置或备用屏幕滚轮应答错误：%q，%v", reply, err)
	}
	if terminal.ScrollAlternate(1) {
		t.Fatal("退出备用屏幕后不应把滚轮交给程序")
	}
}

type resizeProbePTY struct {
	terminalPTY
	onResize func(int, int)
}

func (probe resizeProbePTY) resize(cols, rows int) error {
	probe.onResize(cols, rows)
	return nil
}

func TestTerminalGridResizesBeforePTY(t *testing.T) {
	terminal := displayTerminal(t)
	terminal.ptmx = resizeProbePTY{onResize: func(cols, rows int) {
		if screen := terminal.Snapshot(0); screen.Cols != cols || screen.Rows != rows {
			t.Fatalf("PTY 开始重绘时网格仍是 %d×%d，期望 %d×%d", screen.Cols, screen.Rows, cols, rows)
		}
	}}
	terminal.Resize(42, 5)
}
