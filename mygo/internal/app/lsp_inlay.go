package app

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/lsp"
)

// lspInlayTick 请求并应用内联提示(仅当前活动文档)。
func (a *App) lspInlayTick(tb *ideTab, session *lspSess) {
	if tb.st == nil || tb.buf == nil || !a.prefs.Bool("editor.inlay", true) {
		return
	}
	ver := tb.buf.Version()
	if tb.inlayVer == ver {
		return
	}
	pos := tb.st.CursorPos()
	line := tb.buf.Line(pos.Line)
	start := lsp.Position{Line: pos.Line, Character: 0}
	end := lsp.Position{Line: pos.Line, Character: lsp.ColToUTF16(line, len(line))}
	tb.inlayVer = ver
	uri, client := lsp.PathToURI(a.absPath(tb.path)), session.c
	a.lspJob("inlay", session, func() func() {
		hints, err := client.InlayHint(uri, lsp.Range{Start: start, End: end})
		return func() {
			if err != nil || tb.buf == nil || tb.buf.Version() != ver || tb.languageSession != session || session.c != client {
				return
			}
			var ins []editor.Inlay
			for _, h := range hints {
				off, ok := lspOffset(tb, h.Position)
				if !ok {
					continue
				}
				txt := strings.TrimSpace(h.Label)
				if txt == "" {
					continue
				}
				ins = append(ins, editor.Inlay{Offset: off, Text: " " + txt, Trailing: false})
			}
			if len(ins) > 24 {
				ins = ins[:24]
			}
			tb.st.SetInlays(ins)
		}
	})
}
