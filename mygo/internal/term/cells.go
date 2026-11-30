package term

import (
	"iter"

	"github.com/charmbracelet/x/ansi"
)

type runCell struct {
	start, end, width int
}

// Cells 按终端格遍历字素，宽度来自原来的格子；演示数据没有快照时才按文本分割。
func (run Run) Cells() iter.Seq2[string, int] {
	return func(yield func(string, int) bool) {
		if run.columns == 0 {
			for remaining := run.Text; remaining != ""; {
				cluster, width := ansi.FirstGraphemeCluster(remaining, ansi.GraphemeWidth)
				if cluster == "" || !yield(cluster, width) {
					return
				}
				remaining = remaining[len(cluster):]
			}
			return
		}
		offset := 0
		for _, cell := range run.cells {
			for ; offset < cell.start; offset++ {
				if !yield(run.Text[offset:offset+1], 1) {
					return
				}
			}
			if !yield(run.Text[cell.start:cell.end], cell.width) {
				return
			}
			offset = cell.end
		}
		for ; offset < len(run.Text); offset++ {
			if !yield(run.Text[offset:offset+1], 1) {
				return
			}
		}
	}
}

func (run Run) Columns() int {
	if run.columns > 0 {
		return run.columns
	}
	return ansi.StringWidth(run.Text)
}
