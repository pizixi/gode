package lsp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"

	"gode/internal/diag"
)

func TestParseDiagnosticCaps(t *testing.T) {
	cases := []struct {
		raw  string
		ws   bool
		doc  bool
		name string
	}{
		{`false`, false, false, ""},
		{`true`, false, true, ""},
		{`{"workspaceDiagnostics":true,"identifier":"gopls"}`, true, false, "gopls"},
		{`{"interFileDependencies":false}`, false, true, ""},
	}
	for _, tc := range cases {
		got := ParseDiagnosticCaps(json.RawMessage(tc.raw))
		if got.WorkspacePull != tc.ws || got.DocumentPull != tc.doc || got.Identifier != tc.name {
			t.Fatalf("ParseDiagnosticCaps(%s) = %+v,想要 ws=%v doc=%v id=%q", tc.raw, got, tc.ws, tc.doc, tc.name)
		}
	}
}

func TestParseWorkspacePull(t *testing.T) {
	// 规范形状:items 里每项是一个文件的报告
	raw := `{"items":[{"kind":"full","uri":"file:///a.go","version":1,"items":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":1}},"severity":1,"message":"e"}]},{"kind":"unchanged","uri":"file:///b.go","resultId":"r1"}]}`
	res := parseWorkspacePull(json.RawMessage(raw))
	if len(res.ByURI) != 1 || res.ByURI["file:///a.go"][0].Message != "e" {
		t.Fatalf("解析 workspace pull:%+v", res)
	}
	if res.FilesChecked != 1 {
		t.Fatalf("unchanged 不计入已检查文件数:%d", res.FilesChecked)
	}
	// 空 / null
	if r := parseWorkspacePull(json.RawMessage("null")); len(r.ByURI) != 0 {
		t.Fatalf("null 应为空结果:%+v", r)
	}
}

func TestMergeWorkspacePull(t *testing.T) {
	a := `{"items":[{"kind":"full","items":[]}]}`
	b := `{"items":[{"kind":"full","items":[{"uri":"file:///x"}]}]}`
	merged := mergeWorkspacePull(json.RawMessage(a), json.RawMessage(b))
	var v struct {
		Items []json.RawMessage `json:"items"`
	}
	if json.Unmarshal(merged, &v) != nil || len(v.Items) != 2 {
		t.Fatalf("合并 items 数量不对:%s", merged)
	}
}

func TestDiagnosticContextCanceledBeforeSend(test *testing.T) {
	var sent bytes.Buffer
	client := &Client{w: &sent, pending: map[int64]chan rpcMsg{}}
	ctx, cancel := context.WithCancel(test.Context())
	cancel()
	_, workspaceErr := client.WorkspaceDiagnosticContext(ctx, DiagnosticCaps{}, "", time.Second)
	_, documentErr := client.DocumentDiagnosticContext(ctx, "file:///a.go", "", time.Second)
	if !errors.Is(workspaceErr, context.Canceled) || !errors.Is(documentErr, context.Canceled) {
		test.Fatalf("应直接返回取消错误：%v，%v", workspaceErr, documentErr)
	}
	if sent.Len() != 0 || len(client.pending) != 0 || len(client.pullParts) != 0 {
		test.Fatal("已取消的诊断不应发送请求或保留等待项")
	}
}

func TestDiagnosticContextCancelsOnlyOwnRequest(test *testing.T) {
	type frame struct {
		ID     int64
		Method string
		Params struct {
			ID                 int64
			PartialResultToken int64
			PreviousResultID   string
		}
	}
	for _, method := range []string{"workspace/diagnostic", "textDocument/diagnostic"} {
		test.Run(method, func(test *testing.T) {
			connection, server := net.Pipe()
			defer connection.Close()
			defer server.Close()
			for _, pipe := range []net.Conn{connection, server} {
				if err := pipe.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
					test.Fatal(err)
				}
			}
			client := NewClient(connection, connection, Handlers{})
			reader := bufio.NewReader(server)
			read := func() frame {
				test.Helper()
				data, err := ReadFrame(reader)
				if err != nil {
					test.Fatal(err)
				}
				var message frame
				if err := json.Unmarshal(data, &message); err != nil {
					test.Fatal(err)
				}
				return message
			}
			ctx, cancel := context.WithCancel(test.Context())
			defer cancel()
			diagnosed := make(chan error, 1)
			go func() {
				defer close(diagnosed)
				defer diag.Recover("测试诊断取消")
				var err error
				if method == "workspace/diagnostic" {
					_, err = client.WorkspaceDiagnosticContext(ctx, DiagnosticCaps{}, "上次", 5*time.Second)
				} else {
					_, err = client.DocumentDiagnosticContext(ctx, "file:///a.go", "上次", 5*time.Second)
				}
				diagnosed <- err
			}()
			request := read()
			token := request.Params.PartialResultToken
			if request.Method != method || request.ID == 0 || token == 0 || request.Params.PreviousResultID != "上次" {
				test.Fatalf("诊断请求不正确：%+v", request)
			}
			client.appendPartial(token, json.RawMessage(`{"items":[]}`))
			hovered := make(chan error, 1)
			go func() {
				defer close(hovered)
				defer diag.Recover("测试并行悬停")
				hovered <- client.Call("textDocument/hover", nil, nil, 5*time.Second)
			}()
			hover := read()
			if hover.Method != "textDocument/hover" || hover.ID == request.ID {
				test.Fatalf("应另有正在等待的悬停请求：%+v", hover)
			}
			cancel()
			if message := read(); message.Method != "$/cancelRequest" || message.Params.ID != request.ID {
				test.Fatalf("应仅取消诊断请求 %d：%+v", request.ID, message)
			}
			if err := <-diagnosed; !errors.Is(err, context.Canceled) {
				test.Fatalf("取消诊断应返回取消错误：%v", err)
			}
			client.appendPartial(token, json.RawMessage(`{"items":[]}`))
			if chunks := client.takePartials(token); len(chunks) != 0 {
				test.Fatal("迟到的片段不应恢复已取消的诊断")
			}
			reply, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": hover.ID, "result": nil})
			if err != nil {
				test.Fatal(err)
			}
			if err := WriteFrame(server, reply); err != nil {
				test.Fatal(err)
			}
			if err, ok := <-hovered; !ok || err != nil {
				test.Fatalf("悬停应正常完成：%v", err)
			}
		})
	}
}
