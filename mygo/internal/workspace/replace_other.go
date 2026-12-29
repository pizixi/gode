//go:build !windows

package workspace

import (
	"errors"
	"os"
	"syscall"
)

func IsFileBusy(err error) bool {
	return errors.Is(err, syscall.EBUSY)
}

func handleReplaceError(_ string, _ string, _ *string, _ os.FileInfo, cause error) error {
	return cause
}
