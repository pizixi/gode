//go:build !windows

package diag

import (
	"os"
	"syscall"
)

func platformChildProcs() ([]ChildProc, error) { return psChildProcs() }

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func redirectStderr(file *os.File) error {
	if err := syscall.Dup2(int(file.Fd()), 2); err != nil {
		return err
	}
	_ = file.Close()
	return nil
}
