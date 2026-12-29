package workspace

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"gode/internal/diag"
	"golang.org/x/sys/windows"
)

// IsFileBusy 识别共享模式冲突和字节范围锁冲突。
func IsFileBusy(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

// 日志程序常允许共享写入，但持有阻止替换的句柄。仅在替换这一步受阻时
// 尝试打开已有文件，保留系统对读写权限、只读属性及共享模式的检查。
func handleReplaceError(name, content string, original *string, before os.FileInfo, cause error) (err error) {
	if before == nil || !(errors.Is(cause, windows.ERROR_ACCESS_DENIED) || IsFileBusy(cause)) {
		return cause
	}
	defer diag.SpanSlow("workspace", "原位保存文件", 100*time.Millisecond, "path", name)()
	diag.L("workspace").Warn("替换文件受阻，尝试原位保存", "path", name, "err", cause)
	file, err := os.OpenFile(name, os.O_RDWR|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()

	// 覆盖文件末尾以后的范围，防止核对后、截短前有其他句柄追加日志。
	handle := windows.Handle(file.Fd())
	var offset windows.Overlapped
	const flags = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	if err := windows.LockFileEx(handle, flags, 0, math.MaxUint32, math.MaxUint32, &offset); err != nil {
		return err
	}
	defer windows.UnlockFileEx(handle, 0, math.MaxUint32, math.MaxUint32, &offset)

	current, err := file.Stat()
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(before, current) ||
		current.Size() != before.Size() || !current.ModTime().Equal(before.ModTime()) {
		return ErrFileChanged
	}
	if original == nil {
		// 用户确认覆盖等场景没有预读版本，先留一份可用于回滚的原文。
		size := int(current.Size())
		backup, err := readSizedText(file, size, size)
		if errors.Is(err, ErrTooLarge) || err == nil && len(backup) != size {
			return ErrFileChanged
		}
		if err != nil {
			return err
		}
		original = &backup
	} else if err := checkOriginal(file, *original); err != nil {
		return err
	}
	if content == *original {
		return nil
	}
	if err := writeInPlace(file, content, len(*original)); err != nil {
		if restoreErr := writeInPlace(file, *original, len(content)); restoreErr != nil {
			return fmt.Errorf("原位保存和恢复原文均失败：%w", errors.Join(err, restoreErr))
		}
		return err
	}
	return nil
}

// 用保存前读到的原始字节核对同长度的修改，避免再分配一份大文件。
func checkOriginal(file *os.File, original string) error {
	var block [64 << 10]byte
	for len(original) > 0 {
		n := min(len(block), len(original))
		if _, err := io.ReadFull(file, block[:n]); err != nil {
			return err
		}
		if string(block[:n]) != original[:n] {
			return ErrFileChanged
		}
		original = original[n:]
	}
	return nil
}

func writeInPlace(file *os.File, text string, previousSize int) error {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := file.WriteString(text); err != nil {
		return err
	}
	// 先完整写入新内容，成功后再移除旧文件多出的尾部。
	if len(text) < previousSize {
		if err := file.Truncate(int64(len(text))); err != nil {
			return err
		}
	}
	return file.Sync()
}
