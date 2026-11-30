package diag

import (
	"errors"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var memoryInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

var windowsCPU struct {
	sync.Mutex
	at    time.Time
	total time.Duration
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	defer windows.CloseHandle(process)
	status, err := windows.WaitForSingleObject(process, 0)
	return err == nil && status != windows.WAIT_OBJECT_0
}

func redirectStderr(file *os.File) error {
	if err := windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(file.Fd())); err != nil {
		return err
	}
	os.Stderr = file
	return nil
}

func sampleProcessRSS() uint64 {
	counters := struct {
		size, pageFaults           uint32
		peakWorkingSet, workingSet uintptr
		poolAndPageFile            [6]uintptr
	}{}
	counters.size = uint32(unsafe.Sizeof(counters))
	if ok, _, _ := memoryInfo.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size)); ok == 0 {
		return 0
	}
	return uint64(counters.workingSet)
}

func sampleProcessCPU() float64 {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user); err != nil {
		return 0
	}
	duration := func(value windows.Filetime) time.Duration {
		return time.Duration(uint64(value.HighDateTime)<<32|uint64(value.LowDateTime)) * 100 * time.Nanosecond
	}
	total, now := duration(kernel)+duration(user), time.Now()
	windowsCPU.Lock()
	defer windowsCPU.Unlock()
	previous, elapsed := windowsCPU.total, now.Sub(windowsCPU.at)
	first := windowsCPU.at.IsZero()
	windowsCPU.total, windowsCPU.at = total, now
	if first || elapsed <= 0 || total < previous {
		return 0
	}
	return float64(total-previous) / float64(elapsed) * 100
}
