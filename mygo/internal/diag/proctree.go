package diag

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gode/internal/hostproc"
)

// ChildProc 是本进程的子进程快照行。
type ChildProc struct {
	Name string
	PID  int
	CPU  float64
	RSS  uint64 // 字节
	Cmd  string
}

var (
	procMu   sync.Mutex
	procList []ChildProc
)

// ChildProcs 返回最近一次采样的子进程，按常驻内存从高到低排列。
func ChildProcs() []ChildProc {
	procMu.Lock()
	defer procMu.Unlock()
	return append([]ChildProc(nil), procList...)
}

func RefreshChildProcs() {
	defer SpanSlow("diag", "查询子进程", 500*time.Millisecond)()
	out, err := platformChildProcs()
	if err != nil {
		L("diag").Warn("查询子进程失败", "err", err)
		return
	}
	slices.SortFunc(out, func(a, b ChildProc) int { return cmp.Or(cmp.Compare(b.RSS, a.RSS), cmp.Compare(a.PID, b.PID)) })
	procMu.Lock()
	procList = out
	procMu.Unlock()
}

func psChildProcs() ([]ChildProc, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-ax", "-o", "pid=,ppid=,pcpu=,rss=,command=")
	hostproc.HideConsole(cmd)
	startedAt := time.Now()
	logger := L("diag")
	logger.Debug("开始查询子进程")
	raw, err := cmd.Output()
	logger.Debug("子进程查询结束", "退出码", cmd.ProcessState.ExitCode(), "耗时", time.Since(startedAt), "错误", err)
	if err != nil {
		return nil, err
	}
	type row struct {
		pid, ppid int
		cpu       float64
		rssKB     uint64
		cmd       string
	}
	byPID := map[int]row{}
	children := map[int][]int{}
	for _, ln := range bytes.Split(raw, []byte{'\n'}) {
		s := strings.TrimSpace(string(ln))
		if s == "" {
			continue
		}
		parts := strings.Fields(s)
		if len(parts) < 5 {
			continue
		}
		pid, _ := strconv.Atoi(parts[0])
		ppid, _ := strconv.Atoi(parts[1])
		cpu, _ := strconv.ParseFloat(parts[2], 64)
		rss, _ := strconv.ParseUint(parts[3], 10, 64)
		cmd := strings.Join(parts[4:], " ")
		byPID[pid] = row{pid: pid, ppid: ppid, cpu: cpu, rssKB: rss, cmd: cmd}
		children[ppid] = append(children[ppid], pid)
	}
	var desc []int
	var walk func(int)
	walk = func(p int) {
		for _, c := range children[p] {
			desc = append(desc, c)
			walk(c)
		}
	}
	walk(os.Getpid())
	var out []ChildProc
	for _, pid := range desc {
		r, ok := byPID[pid]
		if !ok {
			continue
		}
		// 采样用的 ps 自己也是本进程的子进程,不算
		if strings.HasPrefix(r.cmd, "ps -ax") {
			continue
		}
		out = append(out, ChildProc{
			Name: classifyCmd(r.cmd),
			PID:  r.pid,
			CPU:  r.cpu,
			RSS:  r.rssKB * 1024,
			Cmd:  trimCmd(r.cmd),
		})
	}
	return out, nil
}

func classifyCmd(cmd string) string {
	low := strings.ToLower(cmd)
	switch {
	case strings.Contains(low, "gopls"), strings.Contains(low, "rust-analyzer"), strings.Contains(low, "pyright"), strings.Contains(low, "typescript-language-server"):
		return "语言服务"
	case strings.Contains(low, "zsh"), strings.Contains(low, "bash"), strings.Contains(low, "/bin/sh"), strings.Contains(low, "powershell"), strings.Contains(low, "pwsh.exe"), strings.Contains(low, "cmd.exe"):
		return "终端"
	case strings.Contains(low, "git"):
		return "Git"
	default:
		return "子进程"
	}
}

func trimCmd(cmd string) string {
	if len(cmd) > 80 {
		return cmd[:77] + "..."
	}
	return cmd
}

// ResetProcs 清空子进程缓存(测试)。
func ResetProcs() {
	procMu.Lock()
	procList = nil
	procMu.Unlock()
}

// FormatProcLine 供日志 / 诊断。
func FormatProcLine(p ChildProc) string {
	return fmt.Sprintf("%s pid=%d cpu=%s rss=%s", p.Name, p.PID, FormatCPU(p.CPU), FormatBytes(p.RSS))
}
