package app

import (
	"time"
	"weak"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/lsp"
	"gode/internal/symbols"
)

// lspHub 的大纲缓存附在会话外,按文件路径存。
type outlineEntry struct {
	buffer weak.Pointer[editor.Buffer]
	client *lsp.Client
	retry  time.Time
	ver    uint64
	syms   []symbols.Symbol
	busy   bool
}

// symbolsForFile 优先用语言服务器的 documentSymbol,失败退回本地索引。
func (a *App) symbolsForFile(p string) []symbols.Symbol {
	a.scheduleLspSymbols(p)
	if e, ok := a.lspH.outline[p]; ok && len(e.syms) > 0 && !e.busy {
		tab := a.ide.tab(p)
		if tab == nil || tab.buf == nil || tab.buf != e.buffer.Value() || tab.buf.Version() != e.ver {
			return a.ide.fileSyms(p)
		}
		return e.syms
	}
	return a.ide.fileSyms(p)
}

func (a *App) scheduleLspSymbols(rel string) {
	tab := a.ide.tab(rel)
	if tab == nil || tab.buf == nil {
		return
	}
	s := tab.languageSession
	if !a.liveCompletionServer(s) {
		return
	}
	if a.lspH.outline == nil {
		a.lspH.outline = map[string]outlineEntry{}
	}
	ent := a.lspH.outline[rel]
	buf, client := tab.buf, s.c
	ver := buf.Version()
	if ent.client == client && ent.buffer.Value() == buf && (ent.busy || ent.ver == ver && (ent.retry.IsZero() || a.now().Before(ent.retry))) {
		return
	}
	s.docsMu.Lock()
	doc := s.docs[rel]
	synced := doc != nil && doc.bufVer == ver && doc.buffer.Value() == buf
	s.docsMu.Unlock()
	if !synced {
		return
	}
	ent = outlineEntry{buffer: weak.Make(buf), client: client, ver: ver, busy: true}
	a.lspH.outline[rel] = ent
	uri, text := lsp.PathToURI(a.absPath(rel)), buf.Snapshot()
	a.lspJob("outline", s, func() func() {
		raw, err := client.DocumentSymbols(uri)
		syms := lspDocSymbols(raw, text)
		return func() {
			active := a.lspH.outline[rel]
			if active.client != client || active.buffer != ent.buffer || active.ver != ver {
				return
			}
			if buf.Version() != ver || s.c != client {
				delete(a.lspH.outline, rel)
				return
			}
			ent.busy, ent.syms = false, syms
			if err != nil {
				ent.retry = a.now().Add(10 * time.Second)
			}
			a.lspH.outline[rel] = ent
			for _, other := range a.tabsForPath(rel) {
				other.scopeCacheLn = -1
			}
		}
	})
}

func lspDocSymbols(items []lsp.DocSymbol, text editor.Snapshot) []symbols.Symbol {
	var out []symbols.Symbol
	var walk func(list []lsp.DocSymbol, parent int)
	walk = func(list []lsp.DocSymbol, parent int) {
		for _, it := range list {
			kind := lspSymKind(it.Kind)
			if it.Range.Start.Line < 0 || it.Range.Start.Line >= text.LineCount() {
				continue
			}
			col := lsp.ColFromUTF16(text.Line(it.Range.Start.Line), it.Range.Start.Character)
			idx := len(out)
			out = append(out, symbols.Symbol{
				Name: it.Name, Kind: kind, Line: it.Range.Start.Line, Col: col,
				End: max(it.BodyEnd, it.Range.End.Line), Parent: parent, Detail: it.Detail,
			})
			if len(it.Children) > 0 {
				walk(it.Children, idx)
			}
		}
	}
	walk(items, -1)
	return out
}

func lspSymKind(k int) string {
	switch k {
	case 12, 5:
		return "fn"
	case 23:
		return "h"
	case 11:
		return "const"
	case 10:
		return "enum"
	case 8, 22:
		return "struct"
	case 13:
		return "mod"
	default:
		return "type"
	}
}
