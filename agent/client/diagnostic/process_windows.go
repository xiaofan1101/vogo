//go:build windows

package diagnostic

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getProcessMemoryInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

type processMemoryCounters struct {
	Size                  uint32
	PageFaultCount        uint32
	PeakWorkingSetSize    uintptr
	WorkingSetSize        uintptr
	QuotaPeakPagedPool    uintptr
	QuotaPagedPool        uintptr
	QuotaPeakNonPagedPool uintptr
	QuotaNonPagedPool     uintptr
	PagefileUsage         uintptr
	PeakPagefileUsage     uintptr
}

func diskFreeBytes(path string) (*int64, error) {
	directory, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("encode Agent data disk path: %w", err)
	}
	var available uint64
	if err = windows.GetDiskFreeSpaceEx(directory, &available, nil, nil); err != nil {
		return nil, fmt.Errorf("read Agent data disk usage: %w", err)
	}
	if available > uint64(^uint64(0)>>1) {
		maximum := int64(^uint64(0) >> 1)
		return &maximum, nil
	}
	result := int64(available)
	return &result, nil
}

// Windows HANDLE count is not equivalent to a Unix file-descriptor count, so
// omit openFds instead of publishing a fabricated zero or incompatible value.
func openFDCount() *int { return nil }

func processCPUTime() (time.Duration, bool) {
	handle, err := windows.GetCurrentProcess()
	if err != nil {
		return 0, false
	}
	var creation, exit, kernel, user windows.Filetime
	if err = windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return 0, false
	}
	return time.Duration(kernel.Nanoseconds() + user.Nanoseconds()), true
}

func processRSSBytes() *int64 {
	handle, err := windows.GetCurrentProcess()
	if err != nil {
		return nil
	}
	counters := processMemoryCounters{Size: uint32(unsafe.Sizeof(processMemoryCounters{}))}
	result, _, _ := getProcessMemoryInfo.Call(
		uintptr(handle), uintptr(unsafe.Pointer(&counters)), uintptr(counters.Size),
	)
	if result == 0 || uint64(counters.WorkingSetSize) > uint64(^uint64(0)>>1) {
		return nil
	}
	bytes := int64(counters.WorkingSetSize)
	return &bytes
}
