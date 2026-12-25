package app

import (
	"encoding/csv"
	"io"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
)

type mdTablePaste struct {
	seg *mdSeg
	err string
}

const mdPasteTooLarge = "未粘贴，表格过大，请减小数据范围"

// 在独立副本上展开电子表格的矩形区域。引号内的制表符和换行不拆格。
func mdPastedTable(raw, text string, r, col int) (table *mdTable, lastRow, lastCol int, reason string) {
	defer diag.SpanSlow("edit", "解析 Markdown 表格粘贴", 25*time.Millisecond)()
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\uFEFF")))
	reader.Comma = '\t'
	t := parseMdTable(mdLinesKeep(raw))
	endRow, endCol := r-1, col-1
	for {
		fields, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(fields) < 2 {
			return nil, 0, 0, "未粘贴，请检查引号和每行的列数"
		}
		endRow++
		endCol = col + len(fields) - 1
		width := max(t.cols(), endCol+1)
		height := max(len(t.rows)+1, endRow+2)
		if width > mdCellBudget/height {
			return nil, 0, 0, mdPasteTooLarge
		}
		for t.cols() < width {
			t.insertCol(t.cols())
		}
		if endRow >= len(t.rows) {
			t.insertRow(len(t.rows))
		}
		for i, field := range fields {
			*t.cell(endRow, col+i) = mdEscCell(field)
		}
	}
	if endRow < r {
		return nil, 0, 0, "未粘贴，请选择有内容的表格区域"
	}
	t.edited = false
	return t, endRow, endCol, ""
}

// 普通文本沿用系统输入框的插入和撤销。多格粘贴只在原标签、版本和目标格仍有效时提交。
func (a *App) mdPasteTable(tab *ideTab, md *mdState, cell *mdCellEdit, text string) bool {
	if !strings.Contains(text, "\t") {
		return false
	}
	if !md.canEdit(tab) || cell == nil || md.cell != cell {
		return true
	}
	s := cell.seg
	pending := &mdTablePaste{seg: s}
	md.tablePaste = pending
	raw, version, buf := s.raw, md.ver, tab.buf
	row, col := cell.row, cell.col
	a.bg("粘贴 Markdown 表格", func() func() {
		next, r, c, reason := mdPastedTable(raw, text, row, col)
		var replacement string
		if next != nil {
			replacement = next.markdown()
		}
		return func() {
			if md.tablePaste != pending {
				return
			}
			if !md.canEdit(tab) || tab.buf != buf || md.ver != version || md.cell != cell || a.mdSource(tab) || a.ide.cur() != tab {
				md.tablePaste = nil
				return
			}
			original := s.tbl
			if next != nil {
				s.tbl = next
				if mdGridOverBudget(md.segs) {
					reason = mdPasteTooLarge
					s.tbl = original
				}
			}
			if reason != "" {
				pending.err = reason
				uxLog.Warn("未粘贴 Markdown 表格", "原因", reason)
				return
			}
			md.tablePaste = nil
			if a.mdEditBlock(tab, md, s, editor.Edit{End: len(raw), Text: replacement}) {
				md.undoBlock, md.undoVersion = s, md.ver
				md.mdGoCell(s, r, c)
				uxLog.Info("粘贴 Markdown 表格", "行数", r-row+1, "列数", c-col+1)
			} else {
				s.tbl = original
			}
			a.frameSoon()
		}
	})
	return true
}
