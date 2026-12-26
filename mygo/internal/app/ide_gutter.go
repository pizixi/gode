package app

import "github.com/egoist/mygo/ui/editor"

// scopeGutterPad 为范围竖条在行号槽左缘预留宽度(Git 竖条仍在槽右缘)。
const scopeGutterPad = 3.0

type gitBaseline struct {
	text    string
	buffer  *editor.Buffer
	version uint64 // 复用正文缓冲时的版本，第一次编辑后用原文建立独立基线。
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
	if base.buffer == nil || base.text != text || base.version != base.buffer.Version() {
		if text == tb.saved && !tb.textDirty() {
			// MyGo 对同一缓冲区直接返回无差异，行号槽宽度保持不变。
			base.buffer = tb.buf
		} else {
			base.buffer = editor.NewBuffer(text)
			base.buffer.SetLanguage(tb.buf.Language())
		}
		base.version = base.buffer.Version()
	}
	base.text, tb.st.DiffBase = text, base.buffer
}
