package symbols

import (
	"slices"
	"strings"
	"testing"
)

const rustSrc = `use std::collections::HashMap;

pub struct Router {
    routes: HashMap<String, Handler>,
}

impl Router {
    pub fn add(&mut self, path: &str) {
        let key = normalize(path);
    }

    pub fn match_path(&self, path: &str) -> Option<&Handler> {
        let key = normalize(path);
        self.routes.get(&key)
    }
}

fn normalize(path: &str) -> String {
    path.to_lowercase()
}
`

func TestParseSymbolsRust(t *testing.T) {
	ss := Parse("src/router.rs", rustSrc)
	names := map[string]Symbol{}
	for _, s := range ss {
		names[s.Name] = s
	}
	for _, n := range []string{"Router", "impl Router", "add", "match_path", "normalize"} {
		if _, ok := names[n]; !ok {
			t.Fatalf("缺少符号 %q:%+v", n, ss)
		}
	}
	m := names["match_path"]
	if m.Line != 11 || m.End != 14 {
		t.Errorf("match_path 行范围 %d-%d,想要 11-14", m.Line, m.End)
	}
	if ss[m.Parent].Name != "impl Router" {
		t.Errorf("match_path 的外层应是 impl Router,得到 %q", ss[m.Parent].Name)
	}
	chain := Enclosing(ss, 13)
	if len(chain) != 2 || ss[chain[0]].Name != "impl Router" || ss[chain[1]].Name != "match_path" {
		t.Errorf("第 13 行的符号链不对:%v", chain)
	}
	if n := names["Router"]; n.End != 4 {
		t.Errorf("struct Router 应在第 4 行结束,得到 %d", n.End)
	}
}

func TestParseSymbolsOthers(t *testing.T) {
	py := Parse("a.py", "class A:\n    def f(self):\n        pass\n\ndef g():\n    pass\n")
	if len(py) != 3 || py[1].Parent != 0 || py[0].End != 2 || py[2].Parent != -1 {
		t.Errorf("python 符号不对:%+v", py)
	}
	md := Parse("a.md", "# 一\n正文\n## 二\n文\n# 三\n")
	if len(md) != 3 || md[0].End != 3 || md[1].Parent != 0 {
		t.Errorf("markdown 符号不对:%+v", md)
	}
	g := Parse("a.go", "package a\n\ntype T struct {\n\tx int\n}\n\nfunc (t T) M() {\n}\n")
	if len(g) != 2 || g[0].Kind != "struct" || g[1].Name != "M" {
		t.Errorf("go 符号不对:%+v", g)
	}
}

func TestParentCandidates(test *testing.T) {
	ends := []int{30, 10, 20, 8, 10, 12, 11, 25, 30, 9, 40, 22}
	var symbols []Symbol
	for index, end := range ends {
		kind := "fn"
		if index == 2 || index == 7 {
			kind = "const"
		}
		symbols = append(symbols, Symbol{Kind: kind, Line: index, End: end, Parent: -1})
	}
	assignParents(symbols)
	for index, symbol := range symbols {
		want := -1
		for previous := index - 1; previous >= 0; previous-- {
			if symbols[previous].Kind != "const" && symbols[previous].End >= symbol.End {
				want = previous
				break
			}
		}
		if symbol.Parent != want {
			test.Fatalf("第 %d 项的外层为 %d，应为 %d", index, symbol.Parent, want)
		}
	}
}

func TestSparseSymbolText(test *testing.T) {
	short := Parse("router.rs", rustSrc)
	long := Parse("router.rs", rustSrc+strings.Repeat("// 注释\n", 4096))
	if !slices.Equal(long, short) {
		test.Fatal("压缩索引不应改变声明、位置或嵌套关系")
	}
}

func TestWordHelpers(t *testing.T) {
	w, a, b := WordAt("    let key = normalize(path);", 17)
	if w != "normalize" || a != 14 || b != 23 {
		t.Errorf("wordAt = %q %d %d", w, a, b)
	}
	if got := WordHits("normalize(a) + my_normalize(b) + normalize(c)", "normalize"); len(got) != 2 || got[0] != 0 {
		t.Errorf("wordHits 应只命中整词:%v", got)
	}
}
