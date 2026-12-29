package workspace

import (
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestSaveOpenWindowsLog(t *testing.T) {
	fs := NewWithExternal(NewOS(t.TempDir()))
	const path = "access.log"
	before := strings.Repeat("原始记录\r\n", 8192)
	if err := fs.Write(path, before); err != nil {
		t.Fatal(err)
	}
	// 保持写日志的句柄打开，允许读写共享，阻止替换。
	logFile, err := os.OpenFile(fs.Abs(path), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	const shorter = "修改后\r\n"
	if err := WriteAfterRead(fs, path, before, shorter); err != nil {
		t.Fatal(err)
	}
	const appended = "后续记录\r\n"
	if _, err := logFile.WriteString(appended); err != nil {
		t.Fatal(err)
	}
	if got, err := fs.Read(path); err != nil || got != shorter+appended {
		t.Fatalf("旧尾部应移除，原日志句柄应能继续追加，长度 %d，错误 %v", len(got), err)
	}
	if err := WriteAfterRead(fs, fs.Abs(path), shorter, ""); !errors.Is(err, ErrFileChanged) {
		t.Fatalf("应拒绝覆盖刚追加的内容，错误 %v", err)
	}
	if err := WriteAfterRead(fs, fs.Abs(path), "其他值\r\n"+appended, ""); !errors.Is(err, ErrFileChanged) {
		t.Fatalf("应识别同长度的外部修改，错误 %v", err)
	}
	if got, err := fs.Read(path); err != nil || got != shorter+appended {
		t.Fatalf("遇到冲突后磁盘内容 %q，错误 %v", got, err)
	}
	if err := fs.Write(fs.Abs(path), before); err != nil {
		t.Fatal(err)
	}
	if got, err := fs.Read(path); err != nil || got != before {
		t.Fatalf("绝对路径写入长内容失败，长度 %d，错误 %v", len(got), err)
	}
	if entries, err := os.ReadDir(fs.Abs("")); err != nil || len(entries) != 1 {
		t.Fatalf("保存后应清理临时文件，目录内容 %v，错误 %v", entries, err)
	}
}

func TestWindowsSaveRespectsLockAndReadOnly(t *testing.T) {
	fs := NewOS(t.TempDir())
	const path = "保留.txt"
	if err := fs.Write(path, "原文"); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(fs.Abs(path))
	if err != nil {
		t.Fatal(err)
	}
	handle := windows.Handle(file.Fd())
	var offset windows.Overlapped
	if err := windows.LockFileEx(handle, windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &offset); err != nil {
		file.Close()
		t.Fatal(err)
	}
	err = fs.Write(path, "修改")
	windows.UnlockFileEx(handle, 0, 1, 0, &offset)
	file.Close()
	if !IsFileBusy(err) {
		t.Fatalf("字节锁冲突应提示占用，错误 %v", err)
	}
	if err := os.Chmod(fs.Abs(path), 0o444); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(fs.Abs(path), 0o644)
	if err := fs.Write(path, "修改"); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("只读文件应拒绝保存，错误 %v", err)
	}
	if got, err := fs.Read(path); err != nil || got != "原文" {
		t.Fatalf("保存失败后原文 %q，错误 %v", got, err)
	}
}
