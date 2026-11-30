package term

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	consoleDLL             = windows.NewLazySystemDLL("kernel32.dll")
	createConsole          = consoleDLL.NewProc("CreatePseudoConsole")
	updateConsoleAttribute = consoleDLL.NewProc("UpdateProcThreadAttribute")
)

var defaultWindowsShell = sync.OnceValue(func() string {
	for _, name := range []string{"pwsh.exe", "powershell.exe"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	if dir, err := windows.GetSystemDirectory(); err == nil {
		powershell := filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe")
		if _, err := os.Stat(powershell); err == nil {
			return powershell
		}
		return filepath.Join(dir, "cmd.exe")
	}
	return "cmd.exe"
})

func DefaultShell() string { return defaultWindowsShell() }

type windowsPTY struct {
	input, output *os.File
	processID     int
	backend       *conPTYBackend

	mu        sync.Mutex
	console   windows.Handle
	process   windows.Handle
	closeOnce sync.Once
}

func startPTY(shell string, opts Options, env []string) (terminalPTY, bool, error) {
	path, err := exec.LookPath(strings.Trim(strings.TrimSpace(shell), `"`))
	if err != nil || !strings.EqualFold(filepath.Ext(path), ".exe") {
		return nil, false, fmt.Errorf("找不到可用的 Shell，请在终端设置里指定 .exe 文件: %s", shell)
	}
	application, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, false, err
	}
	commandLine, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{path}, opts.ShellArgs...)))
	if err != nil {
		return nil, false, err
	}
	var workingDir *uint16
	if opts.Cwd != "" {
		if workingDir, err = windows.UTF16PtrFromString(opts.Cwd); err != nil {
			return nil, false, err
		}
	}
	block, err := windowsEnvironment(env)
	if err != nil {
		return nil, false, err
	}
	var consoleIn, input, output, consoleOut windows.Handle
	if err := windows.CreatePipe(&consoleIn, &input, nil, 0); err != nil {
		return nil, false, fmt.Errorf("打开终端输入管道: %w", err)
	}
	if err := windows.CreatePipe(&output, &consoleOut, nil, 0); err != nil {
		_ = windows.CloseHandle(consoleIn)
		_ = windows.CloseHandle(input)
		return nil, false, fmt.Errorf("打开终端输出管道: %w", err)
	}
	backend := bundledConPTY()
	size := consoleSize(opts.Cols, opts.Rows)
	console, err := backend.open(size, consoleIn, consoleOut)
	if err != nil && backend != nil {
		log.Warn("内嵌 ConPTY 创建伪终端失败，使用系统 ConPTY", "err", err)
		backend = nil
		console, err = backend.open(size, consoleIn, consoleOut)
	}
	_ = windows.CloseHandle(consoleIn)
	_ = windows.CloseHandle(consoleOut)
	started := false
	defer func() {
		if !started {
			_ = windows.CloseHandle(output)
			_ = windows.CloseHandle(input)
			backend.closeHandle(console)
		}
	}()
	if err != nil {
		return nil, false, fmt.Errorf("创建 Windows 伪终端: %w", err)
	}
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, false, fmt.Errorf("准备终端进程: %w", err)
	}
	defer attrs.Delete()
	if ok, _, err := updateConsoleAttribute.Call(uintptr(unsafe.Pointer(attrs.List())), 0, windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, uintptr(console), unsafe.Sizeof(console), 0, 0); ok == 0 {
		return nil, false, fmt.Errorf("关联 Windows 伪终端: %w", err)
	}
	var info windows.StartupInfoEx
	info.Cb = uint32(unsafe.Sizeof(info))
	info.Flags = windows.STARTF_USESTDHANDLES
	info.ProcThreadAttributeList = attrs.List()
	var process windows.ProcessInformation
	const flags = windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT
	if err := windows.CreateProcess(application, commandLine, nil, nil, false, flags, &block[0], workingDir, &info.StartupInfo, &process); err != nil {
		return nil, false, fmt.Errorf("启动 Shell %s: %w", filepath.Base(path), err)
	}
	_ = windows.CloseHandle(process.Thread)
	started = true
	return &windowsPTY{
		input: os.NewFile(uintptr(input), "conpty-input"), output: os.NewFile(uintptr(output), "conpty-output"),
		console: console, process: process.Process, processID: int(process.ProcessId), backend: backend,
	}, false, nil
}

func windowsEnvironment(env []string) ([]uint16, error) {
	entries := slices.Clone(env)
	slices.SortFunc(entries, func(left, right string) int { return strings.Compare(strings.ToUpper(left), strings.ToUpper(right)) })
	block := make([]uint16, 0, 512)
	for _, value := range entries {
		entry, err := windows.UTF16FromString(value)
		if err != nil {
			return nil, fmt.Errorf("终端环境变量含无效字符: %w", err)
		}
		block = append(block, entry...)
	}
	if len(block) == 0 {
		block = append(block, 0)
	}
	return append(block, 0), nil
}

func consoleSize(cols, rows int) windows.Coord {
	return windows.Coord{X: int16(min(cols, 32767)), Y: int16(min(rows, 32767))}
}

func (p *windowsPTY) pid() int { return p.processID }

func (p *windowsPTY) Read(data []byte) (int, error)  { return p.output.Read(data) }
func (p *windowsPTY) Write(data []byte) (int, error) { return p.input.Write(data) }

func (p *windowsPTY) resize(cols, rows int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.console == 0 {
		return io.ErrClosedPipe
	}
	return p.backend.resizeTo(p.console, consoleSize(cols, rows))
}

func (p *windowsPTY) wait() (int, error) {
	process := p.process
	defer func() {
		p.mu.Lock()
		p.process = 0
		_ = windows.CloseHandle(process)
		p.mu.Unlock()
	}()
	if _, err := windows.WaitForSingleObject(process, windows.INFINITE); err != nil {
		return -1, err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(process, &code); err != nil {
		return -1, err
	}
	return int(code), nil
}

func (p *windowsPTY) finish(readDone <-chan struct{}) {
	_ = p.Close()
	select {
	case <-readDone:
	case <-time.After(2 * time.Second):
		log.Warn("等待 ConPTY 输出关闭超时", "pid", p.processID)
	}
	_ = p.output.Close()
}

func (p *windowsPTY) Close() error {
	p.closeOnce.Do(func() {
		p.mu.Lock()
		console := p.console
		p.console = 0
		p.mu.Unlock()
		p.backend.closeHandle(console)
		p.mu.Lock()
		if p.process != 0 {
			_ = windows.TerminateProcess(p.process, 1)
		}
		p.mu.Unlock()
		_ = p.input.Close()
	})
	return nil
}
