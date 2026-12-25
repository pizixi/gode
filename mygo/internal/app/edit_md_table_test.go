package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const mdTableSample = "# 接口\n\n前言一段。\n\n| 方法 | 路径 | 说明 |\n| :--- | :-: | ---: |\n| GET | /users | 列表 |\n| POST | /users | 新建 \\| 或更新 |\n\n```\n| 不是 | 表格 |\n| --- | --- |\n```\n\n结尾。\n"

// 分段后各段首尾相接必须恰好是原文,围栏代码块里的 | 不算表格。
func TestMdSplitSegsRoundTrip(t *testing.T) {
	for _, src := range []string{
		mdTableSample,
		"| a |\n| - |\n| 1 |",
		"正文\n\n| a | b |\n|---|---|\n",
		"| a | b |\n|---|---|\n| 1 | 2 |\n\n\n| c |\n|---|\n| 3 |\n\n尾",
		"没有表格\n\n- 列表\n",
	} {
		segs := mdSplitSegs(src)
		md := &mdState{segs: segs}
		if got := md.segsText(); got != src {
			t.Errorf("拼回与原文不一致:\n got=%q\nwant=%q", got, src)
		}
	}
	segs := mdSplitSegs(mdTableSample)
	n := 0
	for _, s := range segs {
		if s.table {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("围栏里的不算表格,应只有 1 张:%d", n)
	}
	if segs[0].table || segs[len(segs)-1].table {
		t.Fatal("首尾必须是正文段")
	}
	// 表格在文档开头 / 结尾时补空正文段
	first := mdSplitSegs("| a |\n| - |\n")
	if len(first) != 3 || first[0].table || !first[1].table || first[2].table {
		t.Fatalf("表格在首尾应补空段:%d", len(first))
	}
}

func TestMdTableParseAndSerialize(t *testing.T) {
	lines := mdLinesKeep("| 方法 | 路径 | 说明 |\n| :--- | :-: | ---: |\n| GET | /users | 列表 |\n| POST | /users | 新建 \\| 或更新 |\n")
	tbl := parseMdTable(lines)
	if tbl.cols() != 3 || len(tbl.rows) != 2 {
		t.Fatalf("解析不对:%+v", tbl)
	}
	if string(tbl.align) != "lcr" {
		t.Fatalf("对齐不对:%q", tbl.align)
	}
	if tbl.rows[1][2] != `新建 \| 或更新` {
		t.Fatalf("转义的竖线应原样保留:%q", tbl.rows[1][2])
	}
	out := tbl.markdown()
	// 序列化后再解析,内容与对齐一致
	again := parseMdTable(mdLinesKeep(out + "\n"))
	if again.cols() != 3 || len(again.rows) != 2 || string(again.align) != "lcr" || again.rows[1][2] != tbl.rows[1][2] {
		t.Fatalf("往返不一致:\n%s", out)
	}
	// 输入框里键入的 | 序列化时要转义
	tbl.rows[0][0] = "a|b"
	if !strings.Contains(tbl.markdown(), `a\|b`) {
		t.Fatalf("未转义的 | 应被转义:\n%s", tbl.markdown())
	}
}

func TestMdTableOps(t *testing.T) {
	tbl := parseMdTable(mdLinesKeep("| a | b |\n|---|---|\n| 1 | 2 |\n"))
	tbl.insertRow(0)
	tbl.insertRow(len(tbl.rows))
	if len(tbl.rows) != 3 || tbl.rows[0][0] != "" || tbl.rows[1][0] != "1" {
		t.Fatalf("插入行不对:%v", tbl.rows)
	}
	tbl.deleteRow(0)
	tbl.insertCol(1)
	if tbl.cols() != 3 || tbl.head[1] != "" || tbl.head[2] != "b" || tbl.rows[0][2] != "2" || len(tbl.align) != 3 {
		t.Fatalf("插入列不对:%v %v", tbl.head, tbl.rows)
	}
	tbl.deleteCol(1)
	tbl.deleteCol(0)
	tbl.deleteCol(0) // 只剩一列时不再删
	if tbl.cols() != 1 {
		t.Fatalf("至少保留一列:%d", tbl.cols())
	}
	tbl.setAlign(0, 'r')
	if !tbl.edited || !strings.Contains(tbl.markdown(), "--:") {
		t.Fatalf("右对齐应写成 --:\n%s", tbl.markdown())
	}
}

func TestMdTableMovesKeepAlignment(t *testing.T) {
	tbl := parseMdTable(mdLinesKeep("| 甲 | 乙 |\n|:---|---:|\n|一|二|备注|\n|三|四|\n"))
	tbl.moveRow(1, 0)
	tbl.moveCol(0, 1)
	again := parseMdTable(mdLinesKeep(tbl.markdown()))
	if again.head[0] != "乙" || string(again.align) != "rl" || again.rows[0][0] != "四" || again.rows[1][2] != "备注" {
		t.Fatalf("移动应保留行数据、标题、对齐和额外字段 %+v", again)
	}
}

func TestMdTableCellKeepsSource(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/api.md", true)
	tab := a.ide.cur()
	const src = "甲|乙\n:----|---:\n**一** |  二\n三 | 四\n\n~~~go\nvar x int\n~~~"
	tab.buf.Set(src)
	a.setMdMode(tab, false)
	tt.Frame()
	md := tab.md
	s := md.segs[1]
	md.mdGoCell(s, 0, 1)
	for _, input := range []string{"新增 ", "新增 | 值"} {
		a.mdWriteCell(tab, md, md.cell, input)
	}
	if got := tab.buf.String(); got != strings.Replace(src, "二", `新增 \| 值`, 1) || md.segsText() != got {
		t.Fatalf("只应修改当前单元格 %q", got)
	}
	a.mdWriteCell(tab, md, md.cell, md.cell.original)
	if tab.buf.String() != src {
		t.Fatal("取消应逐字节恢复输入前的表格")
	}
	md.mdGoCell(s, -1, 0)
	a.mdWriteCell(tab, md, md.cell, "")
	if got := parseMdTable(mdLinesKeep(s.raw)); got.cols() != 2 || got.head[1] != "乙" {
		t.Fatal("清空无外侧竖线的表头首格不应减少列数")
	}
}

// Find 也能找到被裁掉的文字，必须检查在滚动区内真正可见的矩形。
func visibleMdTablePart(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	b, ok := tt.Find(name)
	if !ok || b.W <= 0 || b.H <= 0 {
		t.Fatalf("表格中的 %q 不可见，区域 %+v", name, b)
	}
	return b
}

func TestMdTableVisibleCells(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/api.md", true)
	tab := a.ide.cur()
	a.setMdMode(tab, false)
	tt.Frame()
	for _, width := range []int{1280, 820, 1180} {
		tt.SetSize(width, 800)
		head := visibleMdTablePart(t, tt, "方法")
		first := visibleMdTablePart(t, tt, "GET")
		last := visibleMdTablePart(t, tt, "新建用户")
		tools := visibleMdTablePart(t, tt, "添加行")
		if head.Y+head.H > first.Y || first.Y+first.H > last.Y || last.Y+last.H > tools.Y {
			t.Fatalf("表头、数据行和操作栏重叠 %+v %+v %+v %+v", head, first, last, tools)
		}
		body := visibleMdTablePart(t, tt, "Markdown 文档")
		copyBtn := visibleMdTablePart(t, tt, "复制为 Markdown")
		if copyBtn.X+copyBtn.W < body.X+body.W-a.mdCellHeight() {
			t.Fatalf("表格应铺满正文，正文 %+v，右上角复制按钮 %+v", body, copyBtn)
		}
	}
	original := tab.buf.String()
	first := visibleMdTablePart(t, tt, "GET")
	tt.ClickAt(first.X+first.W/2, first.Y+first.H/2)
	if n, ok := tt.Access("表格第 2 行第 1 列"); !ok || !n.Focused || n.Offscreen {
		t.Fatalf("点首格应进入编辑，输入框 %+v", n)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("PATCH")
	if tab.buf.String() != strings.Replace(original, "GET", "PATCH", 1) {
		t.Fatalf("单元格输入应只修改原文中对应位置，得到 %q", tab.buf.String())
	}
	tt.Key(0, ui.KeyEscape)
	visibleMdTablePart(t, tt, "GET")
	if tab.buf.String() != original {
		t.Fatal("取消编辑应恢复原文")
	}
}

func TestMdTableHorizontalScroll(t *testing.T) {
	a, tt := demoIDE(t)
	tt.SetSize(820, 700)
	a.ide.openFile("docs/table-wide.md", true)
	a.setMdMode(a.ide.cur(), false)
	tt.Frame()
	first := visibleMdTablePart(t, tt, "服务端")
	before := visibleMdTablePart(t, tt, "添加列")
	if end, ok := tt.Find("复制为 Markdown"); !ok || end.W > 0 {
		t.Fatal("宽表的末列应位于视口外")
	}
	tt.Scroll(first.X+first.W/2, first.Y+first.H/2, 2000, 0)
	visibleMdTablePart(t, tt, "复制为 Markdown")
	visibleMdTablePart(t, tt, "main")
	if after := visibleMdTablePart(t, tt, "添加列"); after != before {
		t.Fatalf("横向滚动不应带走工具栏 %+v -> %+v", before, after)
	}
}

func TestMdTableWrappedRow(t *testing.T) {
	a, tt := demoIDE(t)
	tt.SetSize(820, 700)
	a.ide.openFile("docs/api.md", true)
	tab := a.ide.cur()
	long := strings.Repeat("这段说明需要换行", 7)
	tab.buf.Set(strings.Replace(tab.buf.String(), "用户列表", long, 1))
	a.setMdMode(tab, false)
	tt.Frame()
	wrapped := visibleMdTablePart(t, tt, long)
	next := visibleMdTablePart(t, tt, "新建用户")
	if wrapped.H <= next.H || wrapped.Y+wrapped.H > next.Y {
		t.Fatalf("换行应撑开行高，不能覆盖下一行 %+v %+v", wrapped, next)
	}
}

func TestMdTableEmptyAddUndo(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/table-empty.md", true)
	tab := a.ide.cur()
	original := tab.buf.String()
	a.setMdMode(tab, false)
	tt.Frame()
	visibleMdTablePart(t, tt, "事项")
	if err := tt.Click("添加行"); err != nil {
		t.Fatal(err)
	}
	if n, ok := tt.Access("表格第 2 行第 1 列"); !ok || !n.Focused || n.Offscreen {
		t.Fatalf("添加首行后应聚焦可见的首格 %+v", n)
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	visibleMdTablePart(t, tt, "事项")
	if tab.buf.String() != original {
		t.Fatal("撤销应恢复只有表头的原文")
	}
}

func TestMdTableInMixedDocument(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/api.md", true)
	tab := a.ide.cur()
	src := "[接口][api]\n\n" + mdTableSample + "\n[api]: guide.md\n"
	tab.buf.Set(src)
	a.setMdMode(tab, false)
	tt.Frame()
	if tab.md.reader == nil {
		t.Fatal("引用链接应触发整篇文档布局")
	}
	visibleMdTablePart(t, tt, "方法")
	visibleMdTablePart(t, tt, "POST")
	visibleMdTablePart(t, tt, "添加列")
	if tab.buf.String() != src {
		t.Fatal("显示混排文档不应修改原文")
	}
}

func TestMdTableKeyboard(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/api.md", true)
	tab := a.ide.cur()
	a.setMdMode(tab, false)
	tt.Frame()
	md := tab.md
	s := md.segs[1]
	original := tab.buf.String()
	md.mdGoCell(s, 1, 2)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if len(s.tbl.rows) != 3 || md.cell == nil || md.cell.row != 2 || md.cell.col != 0 {
		t.Fatal("末格 Tab 应换到新行首格")
	}
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	if md.cell == nil || md.cell.row != 1 || md.cell.col != 2 {
		t.Fatal("反向换格应回到上一行末尾")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if md.cell != nil || !tab.buf.Undo() || tab.buf.String() != original {
		t.Fatal("退出输入框后应能一步撤销新增行")
	}
}

func TestMdTablePasteRange(t *testing.T) {
	const src = "| 方法 | 路径 |\n| --- | ---: |\n| GET | /users |"
	table, r, c, reason := mdPastedTable(src, "/list\t\"A|B\"\r\n/other\t\"两行\n内容\"\r\n", 0, 1)
	if reason != "" || r != 1 || c != 2 || table.cols() != 3 || len(table.rows) != 2 || table.align[1] != 'r' {
		t.Fatalf("粘贴区域和列对齐不符 %+v %s", table, reason)
	}
	again := parseMdTable(mdLinesKeep(table.markdown()))
	if again.rows[0][0] != "GET" || again.rows[0][2] != `A\|B` || again.rows[1][2] != "两行 内容" {
		t.Fatal("应保留范围外的数据并转义竖线和换行")
	}
	for _, text := range []string{"x\ty\nz", strings.Repeat("x\ty\n", mdCellBudget)} {
		if next, _, _, why := mdPastedTable(src, text, 0, 0); next != nil || why == "" {
			t.Fatal("列数不一致或超出上限时不能返回部分数据")
		}
	}
}

func TestMdTablePasteSharedBuffer(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/api.md", true)
	tab := a.ide.cur()
	a.setMdMode(tab, false)
	tt.Frame()
	md := tab.md
	s := md.segs[1]
	src := tab.buf.String()
	md.mdGoCell(s, 0, 1)
	if a.mdPasteTable(tab, md, md.cell, "单格") {
		t.Fatal("普通文字应由输入框处理")
	}
	if !a.mdPasteTable(tab, md, md.cell, "/new\t新增\n/other\t其他") || s.tbl.rows[0][2] != "新增" || md.cell.row != 1 || md.cell.col != 2 {
		t.Fatal("应以当前格为起点向右、向下粘贴并定位末格")
	}
	if md.undoBlock != s || md.undoVersion != tab.buf.Version() || !tab.buf.Undo() || tab.buf.String() != src {
		t.Fatal("多格粘贴应为单次可撤销的修改")
	}
}

// 含表格的文档:打开不改文件;改一个单元格只重写这张表,前后的正文原样不动。
func TestMdSegsEditWriteBack(t *testing.T) {
	a, tt := demoIDE(t)
	a.ide.openFile("docs/api.md", true)
	a.setMdMode(a.ide.cur(), false)
	tt.Frame()
	tb := a.ide.cur()
	md := tb.md
	if md == nil || md.segs == nil {
		t.Fatalf("应分段:%+v", md)
	}
	before := tb.buf.String()
	if tb.dirty() {
		t.Fatal("只打开不能弄脏")
	}
	var tseg *mdSeg
	for _, s := range md.segs {
		if s.table {
			tseg = s
		}
	}
	tseg.tbl.rows[0][2] = "全部用户"
	tseg.tbl.edited = true
	a.mdWriteSegs(tb, md, tseg)
	got := tb.buf.String()
	if !strings.Contains(got, "全部用户") || !strings.HasPrefix(got, "# 接口\n\n| 方法") || !strings.HasSuffix(got, "\n\n以上接口都返回 JSON。\n") {
		t.Fatalf("写回应只改表格:\n%s", got)
	}
	if !tb.dirty() || md.ver != tb.buf.Version() {
		t.Fatal("写回后应变脏且版本对齐")
	}
	// 排队的结构修改在下一次构建开头执行并写回
	a.mdQueue(md, tseg, "添加行", func() { tseg.tbl.insertRow(len(tseg.tbl.rows)) })
	tt.Frame()
	if n := strings.Count(tb.buf.String(), "\n|"); n != 5 { // 表头 + 分隔 + 3 行
		t.Fatalf("添加行后应有 5 行竖线行,得到 %d:\n%s", n, tb.buf.String())
	}
	_ = before
}
