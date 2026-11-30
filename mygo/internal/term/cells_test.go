package term

import (
	"slices"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/vt"
)

func TestSnapshotKeepsEmulatorCellBoundaries(t *testing.T) {
	terminal := &Term{em: vt.NewSafeEmulator(12, 1), cols: 12, rows: 1}
	terminal.em.SetCell(0, 0, &uv.Cell{Content: "🇨", Width: 2})
	terminal.em.SetCell(2, 0, &uv.Cell{Content: "🇳", Width: 2})
	terminal.em.SetCell(4, 0, &uv.Cell{Content: "é", Width: 1})
	terminal.em.SetCell(5, 0, &uv.Cell{Content: "│", Width: 1})
	terminal.em.SetCell(7, 0, &uv.Cell{Content: "X", Width: 1})
	line := terminal.Snapshot(0).Lines[0]
	if len(line) != 1 || line[0].Columns() != 8 {
		t.Fatalf("快照应保留八格（含中间空格，不含行尾空白）：%+v", line)
	}
	var texts []string
	var widths []int
	for cluster, width := range line[0].Cells() {
		texts, widths = append(texts, cluster), append(widths, width)
	}
	if !slices.Equal(texts, []string{"🇨", "🇳", "é", "│", " ", "X"}) || !slices.Equal(widths, []int{2, 2, 1, 1, 1, 1}) {
		t.Fatalf("独立区域指示符不能合成旗帜，字素和占格为 %q / %v", texts, widths)
	}
}

func TestSnapshotKeepsConcealAndDecoratedSpaces(t *testing.T) {
	terminal := &Term{em: vt.NewSafeEmulator(5, 2), cols: 5, rows: 2}
	terminal.em.SetCell(0, 0, &uv.Cell{Content: "A", Width: 1, Style: uv.Style{Attrs: uv.AttrConceal}})
	terminal.em.SetCell(1, 0, &uv.Cell{Content: "B", Width: 1})
	terminal.em.SetCell(2, 1, &uv.Cell{Content: " ", Width: 1, Style: uv.Style{Attrs: uv.AttrStrikethrough}})
	screen := terminal.Snapshot(0)
	if line := screen.Lines[0]; len(line) != 2 || !line[0].Conceal || line[1].Conceal {
		t.Fatalf("隐藏和普通字符必须分段：%+v", line)
	}
	if line := screen.Lines[1]; len(line) != 2 || !line[1].Strike || line[1].Text != " " {
		t.Fatalf("有删除线的行尾空格不能裁掉：%+v", line)
	}
}
