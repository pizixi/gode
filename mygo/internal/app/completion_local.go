package app

import (
	"maps"
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/symbols"
	"gode/internal/workspace"
)

func (a *App) completeLocal(session *completionSession) {
	session.server, session.client = nil, nil
	desk := a.ide
	files, fs := desk.filesCache, desk.fs
	cached := maps.Clone(desk.symCache)
	symEpoch, filesEpoch := desk.symEpoch, desk.filesEpoch
	opened := make(map[string]editor.Snapshot)
	for _, group := range [][]*ideTab{desk.tabs, desk.tabs2} {
		for _, tab := range group {
			if isFileTab(tab) && !tab.diff && tab.buf != nil {
				opened[tab.path] = tab.buf.Snapshot()
			}
		}
	}
	text := session.buffer.Snapshot()
	prefix := session.req.Prefix
	a.bg("索引本地补全", func() func() {
		defer diag.SpanSlow("ide", "索引本地补全", 200*time.Millisecond)()
		if files == nil && fs != nil {
			files, _ = collectProjectFiles(session.ctx, fs)
		}
		updated := make(map[string]symEntry)
		seen := make(map[string]bool)
		var items []editor.Completion
		add := func(label, detail string, kind editor.CompletionKind, doc string) {
			if seen[label] || label == prefix || fuzzy(prefix, label) < 0 {
				return
			}
			seen[label] = true
			items = append(items, editor.Completion{Label: label, Detail: detail, Kind: kind, Documentation: doc})
		}
		count := 0
		for _, filename := range files {
			if session.ctx.Err() != nil {
				return nil
			}
			if symbols.Lang(filename) == "" {
				continue
			}
			count++
			if count > 600 {
				break
			}
			snapshot, open := opened[filename]
			var version uint64
			if open {
				version = snapshot.Version() + 1
			}
			entry, ok := cached[filename]
			if !ok || entry.ver != version {
				var source string
				if open {
					if snapshot.Len() > localIndexFileLimit {
						continue
					}
					source = snapshot.String()
				} else {
					var err error
					source, err = workspace.ReadLimit(fs, filename, localIndexFileLimit)
					if err != nil {
						continue
					}
				}
				entry = symEntry{ver: version}
				if source != "" && !strings.ContainsRune(source, 0) {
					entry.syms = symbols.Parse(filename, source)
				}
				updated[filename] = entry
			}
			for _, symbol := range entry.syms {
				if symbol.Kind != "h" && symbol.Kind != "impl" && symbol.Kind != "mod" {
					add(symbol.Name, path.Base(filename), symKind(symbol.Kind), symbol.Detail)
				}
			}
		}
		for line := range text.LineCount() {
			if session.ctx.Err() != nil {
				return nil
			}
			content := text.Line(line)
			for start := 0; start < len(content); {
				if !symbols.IsWordByte(content[start]) {
					start++
					continue
				}
				end := start + 1
				for end < len(content) && symbols.IsWordByte(content[end]) {
					end++
				}
				if word := content[start:end]; len(word) > 3 && !symbols.IsKeyword(word) {
					add(word, "当前文件", editor.CompletionText, "")
				}
				start = end
			}
		}
		return func() {
			if !a.currentCompletion(session) {
				return
			}
			if desk.symEpoch == symEpoch && desk.filesEpoch == filesEpoch {
				if desk.filesCache == nil && files != nil {
					desk.filesCache = files
					desk.filesEpoch++
				}
				if desk.symCache == nil {
					desk.symCache = updated
				} else {
					maps.Copy(desk.symCache, updated)
				}
			}
			if len(items) == 0 && session.req.Explicit {
				session.message = "没有匹配的补全项"
				return
			}
			a.closeCompletion()
			session.tab.st.ShowCompletions(session.req.Offset-len(prefix), items)
		}
	})
}
