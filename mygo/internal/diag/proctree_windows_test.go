package diag

import (
	"io"
	"os"
	"os/exec"
	"testing"

	"gode/internal/hostproc"
)

func TestWindowsChildWorkingSet(t *testing.T) {
	if os.Getenv("GODE_TEST_WAIT_CHILD") == "1" {
		_, _ = os.Stdout.Write([]byte{1})
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestWindowsChildWorkingSet$")
	hostproc.HideConsole(cmd)
	cmd.Env = append(os.Environ(), "GODE_TEST_WAIT_CHILD=1")
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { input.Close(); cmd.Wait(); ResetProcs() }()
	if _, err := io.ReadFull(output, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	RefreshChildProcs()
	for _, child := range ChildProcs() {
		if child.PID == cmd.Process.Pid && child.RSS > 0 && child.Cmd != "" {
			return
		}
	}
	t.Fatal("未读到子进程的工作集")
}
