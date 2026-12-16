package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestMemList(t *testing.T) {
	m := NewMem("p", map[string]string{"src/a.rs": "a", "src/h/x.rs": "x", "Cargo.toml": "c", "README.md": "r"})
	root, _ := m.List("")
	names := []string{}
	for _, e := range root {
		names = append(names, e.Name)
	}
	want := []string{"src", "Cargo.toml", "README.md"}
	for i, w := range want {
		if names[i] != w {
			t.Fatalf("根目录顺序 %v, 想要 %v", names, want)
		}
	}
	src, _ := m.List("src")
	if len(src) != 2 || !src[0].Dir || src[0].Name != "h" || src[1].Path != "src/a.rs" {
		t.Fatalf("src = %+v", src)
	}
	if _, err := m.List("nope"); err == nil {
		t.Fatal("不存在的目录应报错")
	}
}

func TestOSReadWrite(t *testing.T) {
	d := t.TempDir()
	fs := NewOS(d)
	if err := fs.Write("a.txt", "hi"); err != nil {
		t.Fatal(err)
	}
	if s, _ := fs.Read("a.txt"); s != "hi" {
		t.Fatalf("读回 %q", s)
	}
	if _, err := os.Stat(filepath.Join(d, "a.txt.gode-tmp")); err == nil {
		t.Fatal("临时文件应已改名")
	}
	os.MkdirAll(filepath.Join(d, "node_modules"), 0o755)
	os.MkdirAll(filepath.Join(d, "sub"), 0o755)
	es, _ := fs.List("")
	if len(es) != 2 || es[0].Name != "sub" {
		t.Fatalf("应跳过 node_modules 且文件夹在前: %+v", es)
	}
}

func TestDiskWriteKeepsPermissionsAndOtherFiles(t *testing.T) {
	for _, location := range []string{"工作区内", "工作区外"} {
		t.Run(location, func(t *testing.T) {
			dir := t.TempDir()
			const rel = "run.sh"
			name := filepath.Join(dir, rel)
			if err := os.WriteFile(name, []byte("旧内容"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(name, 0o750); err != nil {
				t.Fatal(err)
			}
			neighbor := name + ".gode-tmp"
			if err := os.WriteFile(neighbor, []byte("相邻文件"), 0o644); err != nil {
				t.Fatal(err)
			}
			fs, p := NewWithExternal(NewOS(dir)), rel
			if location == "工作区外" {
				fs, p = NewWithExternal(NewOS(t.TempDir())), name
			}
			if err := fs.Write(p, "新内容"); err != nil {
				t.Fatal(err)
			}
			if got, err := fs.Read(p); err != nil || got != "新内容" {
				t.Fatalf("目标文件内容 %q，错误 %v", got, err)
			}
			if got, err := os.ReadFile(neighbor); err != nil || string(got) != "相邻文件" {
				t.Fatalf("相邻文件内容 %q，错误 %v", got, err)
			}
			if runtime.GOOS != "windows" {
				info, err := os.Stat(name)
				if err != nil {
					t.Fatal(err)
				}
				if got := info.Mode().Perm(); got != 0o750 {
					t.Fatalf("保存后的权限 %o，期望 750", got)
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 2 {
				t.Fatalf("保存后目录内容 %v，错误 %v", entries, err)
			}
		})
	}
}

func TestDiskWriteFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	fs := NewOS(dir)
	if err := fs.Write("source.txt", "旧内容"); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink("source.txt", link); err != nil {
		// 开发者模式等环境允许普通用户创建链接，实际缺少权限时才跳过。
		const privilegeNotHeld = syscall.Errno(1314)
		if runtime.GOOS == "windows" && (errors.Is(err, privilegeNotHeld) || errors.Is(err, os.ErrPermission)) {
			t.Skipf("当前环境不允许创建符号链接：%v", err)
		}
		t.Fatal(err)
	}
	if err := fs.Write("link.txt", "新内容"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(link); err != nil || got != "source.txt" {
		t.Fatalf("符号链接指向 %q，错误 %v", got, err)
	}
	if got, err := fs.Read("source.txt"); err != nil || got != "新内容" {
		t.Fatalf("链接目标内容 %q，错误 %v", got, err)
	}
}

func TestReadSizedTextChecksActualSize(test *testing.T) {
	for _, sample := range []struct {
		name, data  string
		size, limit int
		tooLarge    bool
	}{
		{"空文件", "", 0, 0, false}, {"已缩短", "a", 3, 3, false},
		{"等于上限", "x\x00\xff", 3, 3, false}, {"从零增长", "abc", 0, 3, false},
		{"增长越界", "abcd", 3, 3, true}, {"零额度", "x", 0, 0, true},
	} {
		got, err := readSizedText(strings.NewReader(sample.data), sample.size, sample.limit)
		if sample.tooLarge {
			if !errors.Is(err, ErrTooLarge) || got != "" {
				test.Errorf("%s：超限应拒绝整个文件，得到 %q，%v", sample.name, got, err)
			}
		} else if err != nil || got != sample.data {
			test.Errorf("%s：应保留原字节，得到 %q，%v", sample.name, got, err)
		}
	}
}

func TestCancelableFileRead(test *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	source := strings.NewReader("第一段和第二段")
	reader := textReader{ctx: ctx, source: source}
	var first [3]byte
	if _, err := reader.Read(first[:]); err != nil {
		test.Fatal(err)
	}
	left := source.Len()
	cancel()
	if read, err := reader.Read(first[:]); !errors.Is(err, context.Canceled) || read != 0 || source.Len() != left {
		test.Fatal("取消后不应继续读取下一块")
	}
	if _, err := ReadLimitContext(ctx, NewOS(test.TempDir()), "不存在.txt", MaxRead); !errors.Is(err, context.Canceled) {
		test.Fatal("已取消的打开不应访问磁盘")
	}
}

func BenchmarkReadWorkspaceText(bench *testing.B) {
	for _, size := range []int{4 << 10, 1 << 20, MaxRead} {
		bench.Run(strconv.Itoa(size>>10)+"KiB", func(bench *testing.B) {
			root := NewOS(bench.TempDir())
			if err := os.WriteFile(root.Abs("sample.txt"), []byte(strings.Repeat("x", size)), 0o600); err != nil {
				bench.Fatal(err)
			}
			bench.SetBytes(int64(size))
			bench.ReportAllocs()
			for bench.Loop() {
				text, err := root.Read("sample.txt")
				if err != nil || len(text) != size {
					bench.Fatalf("读取字节数 %d，错误 %v", len(text), err)
				}
			}
		})
	}
}
