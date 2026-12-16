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
	return processWorkingSet(windows.CurrentProcess())
}

func processWorkingSet(process windows.Handle) uint64 {
	counters := struct {
		size, pageFaults           uint32
		peakWorkingSet, workingSet uintptr
		poolAndPageFile            [6]uintptr
	}{}
	counters.size = uint32(unsafe.Sizeof(counters))
	if ok, _, _ := memoryInfo.Call(uintptr(process), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size)); ok == 0 {
		return 0
	}
	return uint64(counters.workingSet)
}

func readProcessTimes(process windows.Handle) (windows.Filetime, time.Duration, error) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(process, &created, &exited, &kernel, &user); err != nil {
		return created, 0, err
	}
	duration := func(value windows.Filetime) time.Duration {
		return time.Duration(uint64(value.HighDateTime)<<32|uint64(value.LowDateTime)) * 100 * time.Nanosecond
	}
	return created, duration(kernel) + duration(user), nil
}

func sampleProcessCPU() float64 {
	_, total, err := readProcessTimes(windows.CurrentProcess())
	if err != nil {
		return 0
	}
	now := time.Now()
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

type childTime struct {
	created windows.Filetime
	total   time.Duration
}

var childCPU struct {
	sync.Mutex
	at       time.Time
	previous map[uint32]childTime
}

func platformChildProcs() ([]ChildProc, error) {
	childCPU.Lock()
	defer childCPU.Unlock()
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	children := make(map[uint32][]uint32)
	names := make(map[uint32]string)
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
		names[entry.ProcessID] = windows.UTF16ToString(entry.ExeFile[:])
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	root := uint32(os.Getpid())
	created, _, err := readProcessTimes(windows.CurrentProcess())
	if err != nil {
		return nil, err
	}
	now := time.Now()
	elapsed := now.Sub(childCPU.at)
	current := map[uint32]childTime{root: {created: created}}
	queue := []uint32{root}
	var out []ChildProc
	for len(queue) > 0 {
		parent := queue[0]
		parentBirth := current[parent].created
		queue = queue[1:]
		for _, pid := range children[parent] {
			if _, seen := current[pid]; seen {
				continue
			}
			h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, pid)
			if err != nil {
				continue
			}
			birth, total, err := readProcessTimes(h)
			memory := processWorkingSet(h)
			windows.CloseHandle(h)
			// PID 复用后，原进程遗留的父编号可能指向更年轻的进程。
			if err != nil || birth.Nanoseconds() < parentBirth.Nanoseconds() {
				continue
			}
			queue = append(queue, pid)
			current[pid] = childTime{created: birth, total: total}
			var usage float64
			if prev, ok := childCPU.previous[pid]; ok && prev.created == birth && total >= prev.total && elapsed > 0 {
				usage = float64(total-prev.total) / float64(elapsed) * 100
			}
			out = append(out, ChildProc{Name: classifyCmd(names[pid]), PID: int(pid), Cmd: names[pid], CPU: usage, RSS: memory})
		}
	}
	childCPU.at, childCPU.previous = now, current
	return out, nil
}
