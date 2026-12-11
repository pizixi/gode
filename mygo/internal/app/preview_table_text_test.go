package app

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"gode/internal/tabular"
)

func TestPreviewPartsKeepAllBytes(test *testing.T) {
	for _, text := range []string{"", strings.Repeat("a", previewPartBytes), strings.Repeat("b", previewPartBytes-1) + "文", strings.Repeat("🌱中文\n", 1800)} {
		_, count := previewPart(text, 0)
		var joined strings.Builder
		for part := 0; part < count; part++ {
			value, _ := previewPart(text, part)
			if !utf8.ValidString(value) || text != "" && value == "" {
				test.Fatal("不能拆开字符或生成多余的空页")
			}
			joined.WriteString(value)
		}
		if joined.String() != text {
			test.Fatal("翻完所有分段后应得到逐字节相同的原文")
		}
	}
}

func TestMarkdownDefaultsToGridAndKeepsFullViewOptional(test *testing.T) {
	app, tester := demoIDE(test)
	app.ide.openFile("docs/api.md", true)
	tab := app.ide.cur()
	before := tab.buf.String()
	tester.Frame()
	var table *mdSeg
	for _, segment := range tab.md.segs {
		if segment.table {
			table = segment
		}
	}
	if table == nil || table.tbl == nil || !tab.showsTableGrid() {
		test.Fatal("Markdown 默认应显示可编辑网格")
	}
	app.setPreviewGrid(tab, false)
	app.toggleMdReadOnly(tab)
	tester.Frame()
	if table.tbl != nil || !tester.HasText(table.raw) || tab.dirty() || tab.buf.String() != before {
		test.Fatal("只读与可编辑预览应能查看相同原文，切换不应写入文件")
	}
}

func TestRecordPreviewUsesOriginalFields(test *testing.T) {
	app := New(Options{Demo: true})
	book, err := tabular.ParseCSV([]byte("名称,说明\n第一条,\"带,逗号\n与换行\"\n第二条,\n"), ".csv", false)
	if err != nil {
		test.Fatal(err)
	}
	tab := &ideTab{id: "data.csv", path: "data.csv", viewer: "table", vw: &viewerState{loaded: true, wb: book}}
	tester := ui.NewTester(func(c *ui.Context) { app.tableView(c, tab) }, 420, 400)
	tester.Frame()
	if tab.vw.tvs[0] == nil || !tab.showsTableGrid() {
		test.Fatal("CSV 默认应建立网格，不能退回记录视图")
	}
	tab.showCellDetail(book.Sheets[0].Cell(1, 1))
	tester.Frame()
	if !tester.HasText("单元格全文") || tab.cellDetail.value != "带,逗号\n与换行" || !tab.showsTableGrid() {
		test.Fatal("阅读长字段应保留换行及底层表格")
	}
	tester.Key(0, ui.KeyEscape)
	app.setPreviewGrid(tab, false)
	tester.Frame()
	if err := tester.Click("下一条"); err != nil {
		test.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText("第二条") || !tester.HasText("（空）") {
		test.Fatal("翻记录应显示对应行与空字段")
	}
}

func TestLongCellKeepsGridAndOriginalText(test *testing.T) {
	value := strings.Repeat("说明🌱", 1600)
	if mdGridOverBudget(mdSplitSegs("| 说明 |\n| --- |\n| " + value + " |\n")) {
		test.Fatal("单个长字段不能使表格降级")
	}
	if hint := tableHoverText(value); !utf8.ValidString(hint) || !strings.Contains(hint, "右键") || len(hint) >= len(value) {
		test.Fatal("超长悬浮提示应有界且提供全文入口")
	}
	if text := "第一行\n第二行"; tableHoverText(text) != text {
		test.Fatal("普通多行字段应完整显示")
	}
}
