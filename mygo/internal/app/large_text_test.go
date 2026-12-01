package app

import (
	"context"
	"strings"
	"testing"

	"gode/internal/workspace"
)

func TestLargeTextJumpAndFindWithMixedLineEndings(t *testing.T) {
	const name = "mixed.log"
	// 第一行的 CRLF 正好跨过扫描块的边界。
	prefix := strings.Repeat("x", largeScanBytes-1) + "\r\n第二行\r"
	fs := workspace.NewWithExternal(workspace.NewMem("项目", map[string]string{name: prefix + "目标\n最后一行"}))
	want := largePos{off: int64(len(prefix)), line: 3}
	for _, req := range []largeRequest{{line: 3}, {query: "目标"}} {
		pg, err := loadLargePage(context.Background(), fs, name, req)
		if err != nil {
			t.Fatal(err)
		}
		if pg.at != want || pg.last != 4 || pg.editor.Buffer.Line(0) != "目标" {
			t.Fatalf("预期从第三行开始，实际起点 %+v，末行 %d，首行 %q", pg.at, pg.last, pg.editor.Buffer.Line(0))
		}
		if req.query != "" && pg.match != want {
			t.Fatalf("匹配位置 %+v，预期 %+v", pg.match, want)
		}
	}
}

func TestLargeTextPageEndsBeforeSplitCRLF(t *testing.T) {
	const name = "page.log"
	line := strings.Repeat("x", largePageBytes-1)
	fs := workspace.NewMem("项目", map[string]string{name: line + "\r\n最后一行"})
	first, err := loadLargePage(context.Background(), fs, name, largeRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if first.next != (largePos{off: int64(len(line)), line: 1}) {
		t.Fatalf("下一页起点 %+v，应位于 CRLF 之前", first.next)
	}
	second, err := loadLargePage(context.Background(), fs, name, largeRequest{at: first.next})
	if err != nil {
		t.Fatal(err)
	}
	if second.last != 2 || second.editor.Buffer.Line(1) != "最后一行" {
		t.Fatalf("末行 %d，第二行内容 %q", second.last, second.editor.Buffer.Line(1))
	}
}

func TestLargeTextPageLimitCountsCR(t *testing.T) {
	const name = "cr.log"
	const line = "日志\r"
	fs := workspace.NewMem("项目", map[string]string{name: strings.Repeat(line, largePageLines+1)})
	pg, err := loadLargePage(context.Background(), fs, name, largeRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if pg.last != largePageLines || pg.next != (largePos{off: int64(len(line) * largePageLines), line: largePageLines + 1}) {
		t.Fatalf("末行 %d，下一页起点 %+v", pg.last, pg.next)
	}
}
