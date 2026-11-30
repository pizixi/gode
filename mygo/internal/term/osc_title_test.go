package term

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/vt"
)

func TestOSCTitleStreaming(test *testing.T) {
	const title = "✳ Claude Code; 向东"
	terminal := &Term{em: vt.NewSafeEmulator(80, 1), cols: 80, rows: 1}
	defer terminal.closeReplies()
	bells, markers := 0, 0
	terminal.em.SetCallbacks(vt.Callbacks{Title: terminal.setTitle, Bell: func() { bells++ }})
	terminal.em.RegisterOscHandler(133, func(data []byte) bool {
		if string(data) == "133;A" {
			markers++
		}
		return true
	})
	for _, begin := range []string{"\x1b]0;", "\x1b]2;"} {
		for _, end := range []string{"\a", "\x1b\\", "\x9c"} {
			data := []byte("前文" + begin + title + end + "\x1b]133;A\a\x1b[31m正文\x1b[0m\a")
			for split := 0; split <= len(data); split++ {
				_, _ = terminal.em.WriteString("\x1b[2J\x1b[H")
				terminal.setTitle("")
				bells, markers = 0, 0
				stream := oscTitleStream{terminal: terminal}
				stream.write(data[:split])
				stream.write(data[split:])
				terminal.ver.Add(1)
				screen := terminal.Snapshot(0)
				if got := terminal.Title(); got != title || text(screen) != "前文正文\n" || bells != 1 || markers != 1 {
					test.Fatalf("%q…%q 在第 %d 字节分块：标题=%q 正文=%q 响铃=%d 标记=%d", begin, end, split, got, text(screen), bells, markers)
				}
				if runs := screen.Lines[0]; len(runs) != 2 || runs[1].Fg != (Color{Kind: 1, Idx: 1}) {
					test.Fatalf("OSC 后的正文颜色丢失：%+v", runs)
				}
			}
		}
	}
}

func TestOSCTitleDropsAbortedOrOversizedPayload(test *testing.T) {
	terminal := &Term{em: vt.NewSafeEmulator(20, 1), cols: 20, rows: 1}
	defer terminal.closeReplies()
	stream := oscTitleStream{terminal: terminal}
	stream.write([]byte("\x1b]2;✳\a\x1b]2;取消\x18A\x1b]0;取消\x1aB"))
	stream.write([]byte("\x1b]0;" + strings.Repeat("X", maxOSCTitleBytes+1) + "\aC"))
	if got := terminal.Title(); got != "✳" || text(terminal.Snapshot(0)) != "ABC\n" {
		test.Fatalf("取消或超长标题改变已有标题或正文：%q %q", got, text(terminal.Snapshot(0)))
	}
}
