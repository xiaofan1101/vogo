package resourceguard

import (
	"context"
	"errors"
	"math"
	"runtime/debug"
	"testing"
)

// 启动时把 Go 的内存软上限设为机器（或容器）内存的 75%；运维已经用 GOMEMLIMIT 设了上限时不改。
func TestInitSetsTheMemoryLimitUnlessOneIsAlreadySet(t *testing.T) {
	previous := debug.SetMemoryLimit(math.MaxInt64)
	t.Cleanup(func() { debug.SetMemoryLimit(previous) })
	total := availableMemory()
	if total <= 0 {
		t.Skip("cannot read the machine memory")
	}
	Init(context.Background())
	if got, want := debug.SetMemoryLimit(-1), int64(float64(total)*memoryLimitRatio); got != want {
		t.Fatalf("memory limit = %d, want %d (75%% of %d)", got, want, total)
	}

	const operatorLimit = 3 << 30
	debug.SetMemoryLimit(operatorLimit)
	Init(context.Background())
	if got := debug.SetMemoryLimit(-1); got != operatorLimit {
		t.Fatalf("a limit set by the operator must be kept, got %d", got)
	}
}

// 重任务开工前看内存：Go 用的内存到了机器内存的 60% 就不开工；读不到机器内存时放行。
func TestHeavyTaskAllowedComparesWithSixtyPercentOfTheMachine(t *testing.T) {
	previous := machineMemory.Load()
	t.Cleanup(func() { machineMemory.Store(previous) })
	inUse := int64(goMemoryInUse())
	// 两次读的内存会有小的浮动，取值离 60% 远一些。
	for _, c := range []struct {
		machine int64
		want    bool
	}{
		{0, true},              // 读不到机器内存
		{inUse, false},         // 用的已经是机器的 100%
		{inUse * 6 / 5, false}, // 用的约是机器的 83%
		{inUse * 5 / 2, true},  // 用的约是机器的 40%
		{inUse * 10, true},     // 用的只有 10%
	} {
		machineMemory.Store(c.machine)
		if got := HeavyTaskAllowed(); got != c.want {
			t.Errorf("machine=%d inUse=%d: HeavyTaskAllowed = %v, want %v", c.machine, inUse, got, c.want)
		}
	}
}

// 磁盘剩余空间低于总量的 10% 或低于 5 GB（取大的）时报 ErrDiskSpaceLow；路径读不到时报那个错误，不当作空间不足。
func TestEnsureDiskSpaceStopsBelowTheFloor(t *testing.T) {
	previousRatio, previousBytes := DiskMinFreeRatio, DiskMinFreeBytes
	t.Cleanup(func() { DiskMinFreeRatio, DiskMinFreeBytes = previousRatio, previousBytes })
	dir := t.TempDir()

	DiskMinFreeRatio, DiskMinFreeBytes = 0, 0
	if err := EnsureDiskSpace(dir); err != nil {
		t.Fatalf("no floor must pass, got %v", err)
	}
	DiskMinFreeRatio, DiskMinFreeBytes = 0, math.MaxUint64
	if err := EnsureDiskSpace(dir); !errors.Is(err, ErrDiskSpaceLow) {
		t.Fatalf("a byte floor above the free space must stop, got %v", err)
	}
	DiskMinFreeRatio, DiskMinFreeBytes = 1, 0
	if err := EnsureDiskSpace(dir); !errors.Is(err, ErrDiskSpaceLow) {
		t.Fatalf("a ratio floor of the whole disk must stop, got %v", err)
	}
	DiskMinFreeRatio, DiskMinFreeBytes = 0, 0
	if err := EnsureDiskSpace(dir + "/missing/child"); err == nil || errors.Is(err, ErrDiskSpaceLow) {
		t.Fatalf("an unreadable path must report its own error, got %v", err)
	}
}
