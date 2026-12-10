package app

import (
	"cmp"
	"errors"
	"slices"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/lsp"
)

func completionRange(text editor.Snapshot, span lsp.Range) (editor.Edit, bool) {
	offset := func(pos lsp.Position) (int, bool) {
		if pos.Line < 0 || pos.Line >= text.LineCount() || pos.Character < 0 {
			return 0, false
		}
		line := text.Line(pos.Line)
		column := lsp.ColFromUTF16(line, pos.Character)
		return text.LineStart(pos.Line) + column, lsp.ColToUTF16(line, column) == pos.Character
	}
	start, startOK := offset(span.Start)
	end, endOK := offset(span.End)
	return editor.Edit{Start: start, End: end}, startOK && endOK && start <= end
}

func completionEdits(text editor.Snapshot, req editor.CompletionRequest, item lsp.CompletionItem) ([]editor.Edit, int, error) {
	start := req.Offset - len(req.Prefix)
	if req.Version != text.Version() || start < 0 || req.Offset > text.Len() || text.Slice(start, req.Offset) != req.Prefix {
		return nil, 0, errors.New("补全位置已变化")
	}
	main := editor.Edit{Start: start, End: req.Offset, Text: cmp.Or(item.InsertText, item.Label)}
	if edit := item.TextEdit; edit != nil {
		span := edit.Range
		if span == nil {
			if edit.Insert == nil || edit.Replace == nil || edit.Insert.Start != edit.Replace.Start || edit.Insert.End.Line != edit.Insert.Start.Line || edit.Insert.End.Character > edit.Replace.End.Character {
				return nil, 0, errors.New("补全的插入与替换范围无效")
			}
			insert, valid := completionRange(text, *edit.Insert)
			if !valid || insert.End < req.Offset {
				return nil, 0, errors.New("补全的插入范围无效")
			}
			span = edit.Replace
		}
		replace, valid := completionRange(text, *span)
		if !valid || span.Start.Line != span.End.Line || req.Offset < replace.Start || req.Offset > replace.End {
			return nil, 0, errors.New("补全的替换范围无效")
		}
		main = replace
		main.Text = edit.NewText
	}
	if item.InsertTextFormat == 2 {
		snippet, err := editor.ParseSnippet(main.Text)
		if err != nil {
			return nil, 0, errors.New("不支持此补全项的代码片段")
		}
		main.Text = snippet.Text()
	}
	main.Text = normEOL(main.Text)
	caret := main.Start + len(main.Text)
	edits := []editor.Edit{main}
	for _, extra := range item.AdditionalTextEdits {
		edit, valid := completionRange(text, extra.Range)
		if !valid {
			return nil, 0, errors.New("附加编辑的位置无效")
		}
		edit.Text = normEOL(extra.NewText)
		if edit.End <= main.Start {
			caret += len(edit.Text) - (edit.End - edit.Start)
		}
		edits = append(edits, edit)
	}
	slices.SortFunc(edits, func(left, right editor.Edit) int {
		return cmp.Or(cmp.Compare(left.Start, right.Start), cmp.Compare(left.End, right.End))
	})
	for index := 1; index < len(edits); index++ {
		prev, next := edits[index-1], edits[index]
		if next.Start < prev.End || next.Start == prev.Start && next.End == prev.End {
			return nil, 0, errors.New("补全的编辑范围重叠")
		}
	}
	return edits, caret, nil
}
