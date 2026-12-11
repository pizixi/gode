package prefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "settings.json")
	s := Open(p)
	if s.Int("a", 7) != 7 || s.Has("a") {
		t.Fatal("默认值")
	}
	s.Set("a", 3)
	s.Set("b", true)
	s.Set("c", "x")
	s2 := Open(p)
	if s2.Int("a", 7) != 3 || !s2.Bool("b", false) || s2.Str("c", "") != "x" {
		t.Fatal("重新打开后应读回写入的值")
	}
	s2.Reset("a")
	if Open(p).Has("a") {
		t.Fatal("Reset 应落盘")
	}
	if _, err := os.Stat(p + ".tmp"); err == nil {
		t.Fatal("不应留下临时文件")
	}
}

func TestBrokenFileKeptAside(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(p, []byte("{坏的"), 0o600)
	s := Open(p)
	if s.Len() != 0 {
		t.Fatal("损坏文件应从空开始")
	}
	m, _ := filepath.Glob(p + ".broken-*")
	if len(m) != 1 {
		t.Fatalf("损坏文件应改名留档,得到 %v", m)
	}
}

func TestMemoryNoDisk(t *testing.T) {
	s := Memory()
	s.Set("k", 1)
	if s.Int("k", 0) != 1 {
		t.Fatal("内存存取")
	}
	s.ResetAll()
	if s.Len() != 0 {
		t.Fatal("ResetAll")
	}
}

func TestOpenBOMAndRecoverFromNull(test *testing.T) {
	path := filepath.Join(test.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("\ufeff{\"editor.indent\": 1}"), 0o600); err != nil {
		test.Fatal(err)
	}
	if got := Open(path).Int("editor.indent", -1); got != 1 {
		test.Fatalf("带 BOM 的设置未载入：%d", got)
	}
	if err := os.WriteFile(path, []byte("null"), 0o600); err != nil {
		test.Fatal(err)
	}
	store := Open(path)
	store.Set("future.option", []string{"示例"})
	store.Set("future.option", []string{"示例"})
	archives, err := filepath.Glob(path + ".broken-*")
	if err != nil || len(archives) != 1 || !Open(path).Has("future.option") {
		test.Fatal("非对象应留档，恢复后的设置仍应可修改")
	}
}

func TestImportPatchReportsFailures(test *testing.T) {
	store := Memory()
	store.Set("保留", true)
	if err := store.ImportPatch([]byte("null")); err == nil || !store.Bool("保留", false) {
		test.Fatal("不能将 null 作为空补丁忽略")
	}
	parent := filepath.Join(test.TempDir(), "非目录")
	if err := os.WriteFile(parent, nil, 0o600); err != nil {
		test.Fatal(err)
	}
	store = Open(filepath.Join(parent, "settings.json"))
	if err := store.ImportPatch([]byte(`{"editor.fontSize":14}`)); err == nil || store.Int("editor.fontSize", 0) != 14 {
		test.Fatal("落盘失败应返回错误，保留本次会话的值供重试")
	}
}
