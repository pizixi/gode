//go:build !windows

package hostproc

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func HideConsole(_ *exec.Cmd) {}

func Group(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if cmd.Cancel != nil {
		cmd.Cancel = func() error {
			if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); errors.Is(err, syscall.ESRCH) {
				return os.ErrProcessDone
			} else {
				return err
			}
		}
	}
}
