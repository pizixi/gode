package app

import "github.com/egoist/mygo/ui/editor"

// scopeGutterPad 为范围竖条在行号槽左缘预留宽度(Git 竖条仍在槽右缘)。
const scopeGutterPad = 3.0

type gitBaseline struct {
	text   string
	buffer *editor.Buffer
}

func (tab *ideTab) sharedBaseline() *gitBaseline {
	if tab.baseline == nil {
		tab.baseline = &gitBaseline{}
	}
	return tab.baseline
}

// syncDiffBase 保证编辑器行号槽的 Git 竖条跟上 HEAD(库用 DiffBase 与缓冲区对比绘制)。
func (a *App) syncDiffBase(tb *ideTab) {
	if !isFileTab(tb) || tb.st == nil || tb.buf == nil || tb.diff {
		return
	}
	var text string
	var found bool
	if a.ide.headOf != nil {
		text, found = a.ide.headOf(tb.path)
	}
	if !found {
		if tb.baseline != nil {
			*tb.baseline = gitBaseline{}
		}
		tb.st.DiffBase = nil
		return
	}
	base := tb.sharedBaseline()
	if base.buffer == nil || base.text != text {
		base.buffer = editor.NewBuffer(text)
		base.buffer.SetLanguage(tb.buf.Language())
	}
	base.text, tb.st.DiffBase = text, base.buffer
}
