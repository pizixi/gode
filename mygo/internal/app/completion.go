package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/lsp"
)

type completionSession struct {
	tab      *ideTab
	buffer   *editor.Buffer
	path     string
	req      editor.CompletionRequest
	ctx      context.Context
	cancel   context.CancelFunc
	due      time.Time
	onDue    func()
	server   *lspSess
	client   *lsp.Client
	items    []lsp.CompletionItem
	selected int
	list     ui.ListState
	message  string
	failed   bool
}

func (a *App) closeCompletion() {
	if session := a.completion; session != nil {
		session.cancel()
		a.completion = nil
	}
}

func (a *App) beginCompletion(tab *ideTab, req editor.CompletionRequest) *completionSession {
	a.closeCompletion()
	ctx, cancel := context.WithCancel(context.Background())
	session := &completionSession{tab: tab, buffer: tab.buf, path: tab.path, req: req, ctx: ctx, cancel: cancel}
	a.completion = session
	return session
}

func (a *App) currentCompletion(session *completionSession) bool {
	tab := session.tab
	if a.completion != session || a.screen != ScreenWork || a.ide.cur() != tab || tab.buf != session.buffer || tab.path != session.path {
		return false
	}
	if tab.buf.Version() != session.req.Version || tab.st == nil || tab.st.ReadOnly || tab.diskRO {
		return false
	}
	selection := tab.st.Selection()
	if selection.Anchor != selection.Head || selection.Head != session.req.Offset {
		return false
	}
	if (session.server != nil || len(session.items) > 0) && tab.mcCount() != 1 {
		return false
	}
	return session.server == nil || a.liveCompletionServer(session.server) && session.server.c == session.client
}

func (a *App) liveCompletionServer(server *lspSess) bool {
	return server != nil && server.state == lspReady && server.c != nil && a.lspOn() && a.lspH.sess[server.root+"|"+server.spec.ID] == server
}

func (a *App) completeAt(tab *ideTab, req editor.CompletionRequest) {
	if tab == nil || tab.buf == nil || tab.st == nil || req.Offset < len(req.Prefix) || req.Offset > tab.buf.Len() {
		return
	}
	session := a.beginCompletion(tab, req)
	if !a.currentCompletion(session) {
		a.closeCompletion()
		return
	}
	if req.Explicit {
		session.message = "正在获取补全…"
		a.queryCompletion(session)
	} else {
		session.due = a.now().Add(100 * time.Millisecond)
		session.onDue = func() { a.queryCompletion(session) }
		a.frameSoon()
	}
}

func (a *App) queryCompletion(session *completionSession) {
	tab, req := session.tab, session.req
	if a.demoCompletionCandidates(session) {
		return
	}
	if server := tab.languageSession; a.liveCompletionServer(server) && server.c.Caps["completionProvider"] && tab.mcCount() == 1 {
		session.server, session.client = server, server.c
	}
	server, client := session.server, session.client
	uri := lsp.PathToURI(a.absPath(tab.path))
	if server == nil || !server.syncBuffer(tab, uri, false) {
		a.completeLocal(session)
		return
	}
	pos, trigger := lspPos(tab, req.Offset), ""
	if !req.Explicit && req.Prefix == "" && req.Offset > 0 {
		last, _ := utf8.DecodeLastRuneInString(tab.buf.Slice(max(0, req.Offset-utf8.UTFMax), req.Offset))
		trigger = string(last)
	}
	a.bg("查询代码补全", func() func() {
		defer diag.SpanSlow("lsp", "查询代码补全", 300*time.Millisecond)()
		var items []lsp.CompletionItem
		var err error
		if server.barrier() {
			items, err = client.CompleteAt(session.ctx, uri, pos, trigger)
		} else {
			err = errors.New("文档同步队列未就绪")
		}
		items = rankedCompletions(items, req.Prefix)
		return func() {
			if !a.currentCompletion(session) {
				return
			}
			if err != nil || len(items) == 0 {
				if err != nil {
					lspLog.Warn("补全请求失败，使用本地候选", "err", err)
				}
				a.completeLocal(session)
				return
			}
			session.items, session.message = items, ""
		}
	})
}

func rankedCompletions(items []lsp.CompletionItem, prefix string) []lsp.CompletionItem {
	items = slices.DeleteFunc(items, func(item lsp.CompletionItem) bool {
		return strings.TrimSpace(item.Label) == "" || fuzzy(prefix, cmp.Or(item.FilterText, item.Label)) < 0
	})
	slices.SortStableFunc(items, func(left, right lsp.CompletionItem) int {
		return strings.Compare(cmp.Or(left.SortText, left.Label), cmp.Or(right.SortText, right.Label))
	})
	if len(items) > 300 {
		return slices.Clone(items[:300])
	}
	return items
}

func (a *App) acceptCompletion(session *completionSession, index int) {
	if !a.currentCompletion(session) || index < 0 || index >= len(session.items) {
		return
	}
	item := session.items[index]
	apply := func(choice lsp.CompletionItem, err error) {
		if !a.currentCompletion(session) {
			return
		}
		if err == nil {
			var edits []editor.Edit
			var caret int
			edits, caret, err = completionEdits(session.buffer.Snapshot(), session.req, choice)
			if err == nil {
				a.closeCompletion()
				session.buffer.Edit(edits...)
				session.tab.st.Select(caret, caret)
				lspLog.Info("接受代码补全", "附加编辑数", len(choice.AdditionalTextEdits))
				return
			}
		}
		lspLog.Warn("未应用补全", "err", err)
		session.items, session.message, session.failed = nil, "未能应用补全，文本未修改。", true
	}
	if !item.NeedsResolve() {
		apply(item, nil)
		return
	}
	session.items, session.message = nil, "正在准备补全…"
	a.bg("解析补全的附加编辑", func() func() {
		defer diag.SpanSlow("lsp", "解析补全的附加编辑", 300*time.Millisecond)()
		resolved, err := session.client.ResolveCompletion(session.ctx, item)
		return func() { apply(resolved, err) }
	})
}
