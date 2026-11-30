package term

import (
	"fmt"
	"strings"
	"testing"
)

func logicalOutput(screen *Screen) string {
	var output strings.Builder
	for row, line := range screen.Lines {
		for _, run := range line {
			output.WriteString(run.Text)
		}
		if !screen.SoftWrapped(row) {
			output.WriteByte('\n')
		}
	}
	return strings.TrimRight(output.String(), "\n")
}

func TestResizeReflowsVisibleAndHistoricalCells(t *testing.T) {
	const styled = "12345中👩‍💻éTAIL"
	const want = styled + "\n\nHARD12\n结束"
	terminal := NewPreview(6, 3, "\x1b[31m"+styled+"\x1b[0m\r\n\r\nHARD12\r\n结束")
	before := terminal.Snapshot(AllHistory)
	if before.ScreenTop == 0 || !before.SoftWrapped(0) || logicalOutput(before) != want {
		t.Fatalf("重排前应有自动换行、显式空行和历史：%q", logicalOutput(before))
	}
	for _, cols := range []int{4, 26, 7, 6, 32} {
		terminal.Resize(cols, 3)
		screen := terminal.Snapshot(AllHistory)
		if got := logicalOutput(screen); got != want {
			t.Fatalf("%d 列重排后内容变化：%q", cols, got)
		}
		if foreground := screen.Lines[0][0].Fg; foreground.Kind != 1 || foreground.Idx != 1 {
			t.Fatalf("%d 列重排后 ANSI 颜色丢失：%+v", cols, foreground)
		}
		for row, line := range screen.Lines {
			width := 0
			for _, run := range line {
				width += run.Columns()
			}
			if width > cols {
				t.Fatalf("第 %d 行的 %d 格越过网格 %d 列", row, width, cols)
			}
		}
	}
	stream := oscTitleStream{terminal: terminal}
	stream.write([]byte("!"))
	if after := logicalOutput(terminal.Snapshot(AllHistory)); after != want+"!" {
		t.Fatalf("调整尺寸后新输出应继续写在原光标：%q", after)
	}
}

func TestResizeKeepsScrollbackAtCapacityAndMapsRows(t *testing.T) {
	terminal := NewPreview(64, 3, "")
	terminal.em.SetScrollbackSize(240)
	var data strings.Builder
	for row := 1; row <= 242; row++ {
		fmt.Fprintf(&data, "日志 %03d · router-demo · 确认保留完整行尾\r\n", row)
	}
	data.WriteString("提示符")
	stream := oscTitleStream{terminal: terminal}
	stream.write([]byte(data.String()))
	before := terminal.Snapshot(AllHistory)
	if before.ScreenTop != 240 {
		t.Fatalf("回看应完整显示 240 行：%d", before.ScreenTop)
	}
	terminal.Resize(13, 3)
	after := terminal.Snapshot(AllHistory)
	anchor, mapped := after.RowFrom(before, 39)
	if !mapped || anchor <= 39 || !strings.HasPrefix(after.Lines[anchor][0].Text, "日志 040") {
		t.Fatalf("原历史行应映射到重排后的开头：%d，%v", anchor, mapped)
	}
	if want, got := logicalOutput(before), logicalOutput(after); got != want {
		t.Fatal("回看已达上限时，缩窄不能淘汰原有输出")
	}
	terminal.Resize(76, 5)
	if want, got := logicalOutput(before), logicalOutput(terminal.Snapshot(AllHistory)); got != want {
		t.Fatal("扩宽后应恢复原有换行")
	}
}

func TestResizeAlternateKeepsPrimaryScrollback(t *testing.T) {
	terminal := NewPreview(12, 3, "第一条历史已经输出\r\n第二条历史已经输出\r\n提示符")
	primary := logicalOutput(terminal.Snapshot(AllHistory))
	stream := oscTitleStream{terminal: terminal}
	stream.write([]byte("\x1b[?1049h12345678\r\nTUI"))
	terminal.Resize(5, 3)
	alternate := terminal.Snapshot(AllHistory)
	if !alternate.Alt || alternate.ScreenTop != 0 || !strings.HasPrefix(text(alternate), "12345\nTUI\n") {
		t.Fatalf("备用屏幕按格裁切，不重排到回看：%q", text(alternate))
	}
	stream.write([]byte("\x1b[?1049l"))
	if resumed := terminal.Snapshot(AllHistory); resumed.Alt || logicalOutput(resumed) != primary {
		t.Fatalf("退出备用屏幕后主屏历史应完整：%q", logicalOutput(resumed))
	}
}
