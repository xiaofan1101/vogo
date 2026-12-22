//go:build !windows

package diagnostic

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func diskFreeBytes(path string) (*int64, error) {
	var state syscall.Statfs_t
	if err := syscall.Statfs(path, &state); err != nil {
		return nil, fmt.Errorf("read Agent data disk usage: %w", err)
	}
	free := uint64(state.Bavail) * uint64(state.Bsize)
	if free > uint64(^uint64(0)>>1) {
		maximum := int64(^uint64(0) >> 1)
		return &maximum, nil
	}
	result := int64(free)
	return &result, nil
}

func openFDCount() *int {
	for _, path := range []string{"/proc/self/fd", "/dev/fd"} {
		entries, err := os.ReadDir(path)
		if err == nil {
			count := len(entries)
			return &count
		}
	}
	return nil
}

func processCPUTime() (time.Duration, bool) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0, false
	}
	user := time.Duration(usage.Utime.Sec)*time.Second + time.Duration(usage.Utime.Usec)*time.Microsecond
	system := time.Duration(usage.Stime.Sec)*time.Second + time.Duration(usage.Stime.Usec)*time.Microsecond
	return user + system, true
}

func processRSSBytes() *int64 {
	if runtime.GOOS != "linux" {
		return nil
	}
	raw, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(raw))
	if len(fields) < 2 {
		return nil
	}
	residentPages, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || residentPages < 0 {
		return nil
	}
	bytes := residentPages * int64(os.Getpagesize())
	return &bytes
}
