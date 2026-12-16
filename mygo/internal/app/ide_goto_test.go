package app

import "testing"

func TestGotoGraphemeColumns(t *testing.T) {
	a := New(Options{Demo: true})
	a.ide.openFile("src/router.rs", true)
	tab := a.ide.cur()
	tab.rules.width = 4
	const prefix = "中文👩‍💻e\u0301\t"
	tab.buf.Set(prefix + "后")
	a.gotoLineInCurrent(0, 8)
	if got := tab.st.Cursor(); got != len(prefix) {
		t.Fatalf("目标应为字节 %d，实际 %d", len(prefix), got)
	}
	tab.st.Select(0, len(prefix))
	if label := a.positionText(tab, false); label != "行 1，列 9 · 已选 5 个字符 · 1 行" {
		t.Fatal(label)
	}
	a.openGotoLine()
	a.ide.gotoLn.text = "1:2"
	a.previewGotoLine()
	a.closeGotoLine()
	if tab.st.Selection().Start() != 0 || tab.st.Cursor() != len(prefix) {
		t.Fatal("取消预览应保留选区")
	}
}

func TestParsePathLine(t *testing.T) {
	cases := []struct {
		q    string
		p    string
		line int
		col  int
		ok   bool
	}{
		{":42", "", 41, 0, true},
		{":10:5", "", 9, 4, true},
		{"src/router.rs:42", "src/router.rs", 41, 0, true},
		{"router.rs:3:8", "router.rs", 2, 7, true},
		{`C:\项目\router.rs:3:8`, `C:\项目\router.rs`, 2, 7, true},
		{"foo", "", 0, 0, false},
		{":", "", 0, 0, false},
	}
	for _, c := range cases {
		p, line, col, ok := parsePathLine(c.q)
		if ok != c.ok || p != c.p || line != c.line || col != c.col {
			t.Fatalf("%q => (%q,%d,%d,%v) want (%q,%d,%d,%v)", c.q, p, line, col, ok, c.p, c.line, c.col, c.ok)
		}
	}
}

func TestParseLineColInvalid(t *testing.T) {
	for _, s := range []string{"", "foo", ":", "12:0", ":5"} {
		if _, _, ok := parseLineCol(s); ok {
			t.Fatalf("%q 应解析失败", s)
		}
	}
	line, col, ok := parseLineCol("42:8")
	if !ok || line != 41 || col != 7 {
		t.Fatalf("42:8 => %d,%d,%v", line, col, ok)
	}
}

func TestGotoLineClamp(t *testing.T) {
	a := New(Options{Demo: true})
	a.ide.openFile("src/router.rs", true)
	tb := a.ide.cur()
	lines := tb.buf.LineCount()
	a.gotoLineInCurrent(9999, 0)
	if p := tb.st.CursorPos(); p.Line != lines-1 {
		t.Fatalf("超界应夹到末行 %d, got %d", lines-1, p.Line)
	}
}
