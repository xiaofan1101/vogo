package diagnostic

import (
	"context"
	"math"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"

	"vogo-agent-client/protocol"
)

// collectHost 补上所在机器的 CPU、内存和磁盘分区；取不到的留空，不影响其他指标上报。
// 在容器里看到的是宿主机的数字。
func (r *Reporter) collectHost(ctx context.Context, report *protocol.DiagnosticReport) {
	// 间隔传 0：返回上次采样到现在的使用率，第一次是进程启动到现在的。
	if percents, err := cpu.PercentWithContext(ctx, 0, false); err != nil || len(percents) == 0 {
		r.logger.Warn("read host CPU metric failed", "error", err)
	} else if percent := percents[0]; !math.IsNaN(percent) {
		percent = min(max(percent, 0), 100)
		report.HostCpuPercent = &percent
	}
	if memory, err := mem.VirtualMemoryWithContext(ctx); err != nil {
		r.logger.Warn("read host memory metric failed", "error", err)
	} else if memory.Total > 0 && memory.Total <= math.MaxInt64 {
		total, used := int64(memory.Total), int64(min(memory.Used, memory.Total))
		report.HostMemoryTotal, report.HostMemoryUsed = &total, &used
	}
	disks, err := r.disks.Collect(ctx)
	if err != nil {
		r.logger.Warn("read host disk metric failed", "error", err)
		return
	}
	report.HostDisks = disks
}
