package lsp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

type CompletionOptions struct {
	Resolve  bool     `json:"resolveProvider"`
	Triggers []string `json:"triggerCharacters"`
}

type CompletionEdit struct {
	Range   *Range `json:"range"`
	Insert  *Range `json:"insert"`
	Replace *Range `json:"replace"`
	NewText string `json:"newText"`
}

type CompletionItem struct {
	Label        string `json:"label"`
	LabelDetails struct {
		Detail      string `json:"detail"`
		Description string `json:"description"`
	} `json:"labelDetails"`
	Kind                int             `json:"kind"`
	Detail              string          `json:"detail"`
	Documentation       any             `json:"documentation"`
	InsertText          string          `json:"insertText"`
	InsertTextFormat    int             `json:"insertTextFormat"`
	FilterText          string          `json:"filterText"`
	SortText            string          `json:"sortText"`
	TextEdit            *CompletionEdit `json:"textEdit"`
	AdditionalTextEdits []TextEdit      `json:"additionalTextEdits"`
	wire                json.RawMessage
}

func (item CompletionItem) Doc() string { return markupText(item.Documentation) }

func (client *Client) Completion(uri string, pos Position) ([]CompletionItem, error) {
	return client.CompleteAt(context.Background(), uri, pos, "")
}

func (client *Client) CompleteAt(ctx context.Context, uri string, pos Position, trigger string) ([]CompletionItem, error) {
	params := docPos(uri, pos)
	params["context"] = map[string]any{"triggerKind": 1}
	if trigger != "" && slices.Contains(client.CompletionOptions.Triggers, trigger) {
		params["context"] = map[string]any{"triggerKind": 2, "triggerCharacter": trigger}
	}
	var raw json.RawMessage
	if err := client.callContext(ctx, "textDocument/completion", params, &raw, 10*time.Second); err != nil {
		return nil, err
	}
	return decodeCompletions(raw, client.CompletionOptions.Resolve)
}

func decodeCompletions(raw json.RawMessage, resolve bool) ([]CompletionItem, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	if raw[0] == '{' {
		var list struct {
			Items json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
		raw = list.Items
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	items := make([]CompletionItem, 0, len(entries))
	for _, entry := range entries {
		var item CompletionItem
		if err := json.Unmarshal(entry, &item); err != nil {
			return nil, err
		}
		if resolve && len(item.AdditionalTextEdits) == 0 {
			item.wire = entry
		}
		items = append(items, item)
	}
	return items, nil
}

func (item CompletionItem) NeedsResolve() bool { return len(item.wire) != 0 }

func (client *Client) ResolveCompletion(ctx context.Context, item CompletionItem) (CompletionItem, error) {
	var resolved struct {
		Label               string     `json:"label"`
		AdditionalTextEdits []TextEdit `json:"additionalTextEdits"`
	}
	err := client.callContext(ctx, "completionItem/resolve", item.wire, &resolved, 5*time.Second)
	if err == nil && resolved.Label != item.Label {
		err = errors.New("语言服务器未返回所选补全项")
	}
	item.AdditionalTextEdits, item.wire = resolved.AdditionalTextEdits, nil
	return item, err
}
