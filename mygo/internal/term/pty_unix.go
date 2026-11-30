//go:build !windows

package term

import (
	"cmp"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"

	"github.com/creack/pty"
)

func DefaultShell() string {
	if runtime.GOOS == "linux" {
		return cmp.Or(os.Getenv("SHELL"), "/bin/bash")
	}
	return cmp.Or(os.Getenv("SHELL"), "/bin/zsh")
}

type unixPTY struct {
	*os.File
	cmd *exec.Cmd
}

func startPTY(shell string, opts Options, env []string) (terminalPTY, bool, error) {
	args := opts.ShellArgs
	if opts.LoginShell {
		args = append([]string{"-l"}, args...)
	}
	cmd := exec.Command(shell, args...)
	cmd.Dir, cmd.Env = opts.Cwd, env
	integrated := false
	if opts.Integration {
		if injected, ok := zshInjectEnv(shell, env); ok {
			cmd.Env, integrated = injected, true
		}
	}
	file, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(opts.Cols), Rows: uint16(opts.Rows)})
	if err != nil {
		return nil, false, err
	}
	return &unixPTY{File: file, cmd: cmd}, integrated, nil
}

func (p *unixPTY) pid() int { return p.cmd.Process.Pid }

func (p *unixPTY) resize(cols, rows int) error {
	return pty.Setsize(p.File, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

func (p *unixPTY) wait() (int, error) {
	err := p.cmd.Wait()
	if p.cmd.ProcessState != nil && p.cmd.ProcessState.Exited() {
		return p.cmd.ProcessState.ExitCode(), nil
	}
	return -1, err
}

func (p *unixPTY) finish(<-chan struct{}) {}

func (p *unixPTY) Close() error {
	pid := p.pid()
	_ = syscall.Kill(-pid, syscall.SIGHUP)
	time.AfterFunc(800*time.Millisecond, func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
	return p.File.Close()
}
