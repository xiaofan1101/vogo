package service

import (
	"database/sql"
	"errors"
	"runtime"
	"testing"
	"time"
)

func TestBuildMemoryInfoKeepsByteUnits(t *testing.T) {
	stats := runtime.MemStats{
		Alloc:      16 * 1024 * 1024,
		TotalAlloc: 32 * 1024 * 1024,
		Sys:        64 * 1024 * 1024,
		NumGC:      7,
	}
	info := buildMemoryInfo(stats)

	if info.Alloc != stats.Alloc || info.TotalAlloc != stats.TotalAlloc || info.Sys != stats.Sys {
		t.Fatalf("memory values must stay in bytes: %#v", info)
	}
	if info.NumGC != stats.NumGC {
		t.Fatalf("unexpected GC count: %d", info.NumGC)
	}
}

func TestCalculateCPUUsagePercent(t *testing.T) {
	usage := calculateCPUUsagePercent(500*time.Millisecond, 2*time.Second, 4)
	if usage != 25 {
		t.Fatalf("expected 25%% process CPU usage, got %.2f", usage)
	}
	if calculateCPUUsagePercent(time.Second, 0, 4) != 0 {
		t.Fatal("zero wall interval must not produce invalid CPU usage")
	}
}

func TestOptionalMonitorSampleErrorAllowsEmptyHistory(t *testing.T) {
	if err := optionalMonitorSampleError(sql.ErrNoRows); err != nil {
		t.Fatalf("empty host sample history must not fail overview: %v", err)
	}
	want := errors.New("query failed")
	if err := optionalMonitorSampleError(want); !errors.Is(err, want) {
		t.Fatalf("unexpected error normalization: %v", err)
	}
}
