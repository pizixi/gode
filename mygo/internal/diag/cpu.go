//go:build !windows

package diag

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	cpuMu         sync.Mutex
	lastRusageCPU time.Duration
	lastRusageAt  time.Time
)

func sampleProcessRSS() uint64 {
	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile("/proc/self/statm"); err == nil {
			fields := strings.Fields(string(data))
			if len(fields) > 1 {
				if pages, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
					return pages * uint64(os.Getpagesize())
				}
			}
		}
	}
	defer SpanSlow("diag", "查询进程内存", 250*time.Millisecond)()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "rss=", "-p", strconv.Itoa(os.Getpid())).Output()
	if err == nil {
		if kb, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64); err == nil && kb > 0 {
			return kb * 1024
		}
	}
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	if runtime.GOOS == "linux" {
		return uint64(ru.Maxrss) * 1024
	}
	return uint64(ru.Maxrss)
}

func timevalDur(t syscall.Timeval) time.Duration {
	return time.Duration(t.Sec)*time.Second + time.Duration(t.Usec)*time.Microsecond
}

func sampleProcessCPU() float64 {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	cpu := timevalDur(ru.Utime) + timevalDur(ru.Stime)
	now := time.Now()
	cpuMu.Lock()
	defer cpuMu.Unlock()
	if lastRusageAt.IsZero() {
		lastRusageCPU, lastRusageAt = cpu, now
		return 0
	}
	dt := now.Sub(lastRusageAt)
	dCPU := cpu - lastRusageCPU
	lastRusageCPU, lastRusageAt = cpu, now
	if dt <= 0 || dCPU < 0 {
		return 0
	}
	return float64(dCPU) / float64(dt) * 100
}
