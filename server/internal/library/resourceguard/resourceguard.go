// Package resourceguard 是进程级的资源保护（2026-12-16 维护人定）：内存、磁盘不能被程序用到机器的上限，用到上限时进程会被系统杀掉。
// 在进程里做不到绝对保证，分层防：
//   - 根本办法是每段逻辑都有上界（流式读写、分批、限并发），这里不管；
//   - 内存软上限：启动时把 Go 的内存上限设为机器或容器内存的 75%，接近时垃圾回收更积极。它是软限制，真正在用的数据超了照样会崩；
//   - 重任务开工前看内存：备份、删除前归档、恢复、租户数据导出（都由 service/tenant/backup 的后台任务执行）开工前 Go 用的内存
//     超过机器内存的 60% 就这一轮不开工，等下一轮；列表的 CSV 导出是流式分批写的，有上界，不在这里看；
//   - 磁盘：写备份之前和写的过程中查剩余空间，剩不到 10% 或 5 GB 就停下这次尝试。
//
// CPU 用满不会让进程崩溃，只会变慢：Go 已按容器的 CPU 配额设并发线程数，重任务数量和接口限流另有上限。
package resourceguard

import (
	"context"
	"errors"
	"math"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
)

const (
	// memoryLimitRatio 是 Go 内存软上限占机器（或容器）内存的比例。
	memoryLimitRatio = 0.75
	// heavyTaskMemoryRatio 是重任务开工时 Go 用的内存不能超过的机器内存比例。
	heavyTaskMemoryRatio = 0.60
)

var (
	// DiskMinFreeRatio、DiskMinFreeBytes：磁盘剩余空间低于总量的这个比例或低于这个字节数（取大的）时不再写备份。
	// 连库测试由 pgtest.Main 关掉（不随本机磁盘剩余失败），测剩余不足的测试自己调高。
	DiskMinFreeRatio        = 0.10
	DiskMinFreeBytes uint64 = 5 << 30
	machineMemory    atomic.Int64
)

// ErrDiskSpaceLow 是磁盘剩余空间不足时 EnsureDiskSpace 返回的报错。
var ErrDiskSpaceLow = errors.New("磁盘剩余空间不足")

// Init 在进程启动时调用：读机器或容器的内存，设 Go 的内存软上限。运维已经用 GOMEMLIMIT 设了上限时不改。
func Init(ctx context.Context) {
	total := availableMemory()
	machineMemory.Store(total)
	if current := debug.SetMemoryLimit(-1); current != math.MaxInt64 {
		g.Log().Infof(ctx, "Go 内存上限已由 GOMEMLIMIT 设为 %d 字节，机器内存 %d 字节", current, total)
		return
	}
	if total <= 0 {
		g.Log().Warning(ctx, "读不到机器内存，不设 Go 内存上限")
		return
	}
	limit := int64(float64(total) * memoryLimitRatio)
	debug.SetMemoryLimit(limit)
	g.Log().Infof(ctx, "Go 内存上限设为 %d 字节（机器内存 %d 字节的 %.0f%%）", limit, total, memoryLimitRatio*100)
}

// availableMemory 返回进程能用的内存：容器有内存上限且小于物理内存时用容器的，否则用物理内存；都读不到时返回 0。
func availableMemory() int64 {
	var physical int64
	if stat, err := mem.VirtualMemory(); err == nil && stat.Total <= math.MaxInt64 {
		physical = int64(stat.Total)
	}
	for _, file := range []string{"/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory/memory.limit_in_bytes"} {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		limit, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
		if err == nil && limit > 0 && (physical == 0 || limit < physical) {
			return limit
		}
	}
	return physical
}

// HeavyTaskAllowed 判断现在能不能开始一个重任务：Go 用的内存（运行时向系统要的，减去已还给系统的）不到机器内存的 60%。
// 读不到机器内存时放行。
func HeavyTaskAllowed() bool {
	total := machineMemory.Load()
	if total <= 0 {
		return true
	}
	return float64(goMemoryInUse()) < float64(total)*heavyTaskMemoryRatio
}

func goMemoryInUse() uint64 {
	samples := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(samples)
	total, released := samples[0].Value.Uint64(), samples[1].Value.Uint64()
	if released > total {
		return 0
	}
	return total - released
}

// EnsureDiskSpace 在写备份之前和写的过程中调用：path 所在磁盘的剩余空间低于总量的 DiskMinFreeRatio 或低于 DiskMinFreeBytes 时
// 返回 ErrDiskSpaceLow。
func EnsureDiskSpace(path string) error {
	usage, err := disk.Usage(path)
	if err != nil {
		return err
	}
	need := max(uint64(float64(usage.Total)*DiskMinFreeRatio), DiskMinFreeBytes)
	if usage.Free < need {
		return ErrDiskSpaceLow
	}
	return nil
}
