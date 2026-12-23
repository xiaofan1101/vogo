package node

import (
	"context"

	"vogo/api/admin/agentmanager/node/v1"
)

// Resources Agent 节点最近一次上报的机器、进程和磁盘分区
func (c *ControllerV1) Resources(ctx context.Context, req *v1.ResourcesReq) (*v1.ResourcesRes, error) {
	data, err := c.agentManagerSvc.NodeResources(ctx, req.Id, req.Range)
	if err != nil {
		return nil, err
	}
	res := &v1.ResourcesRes{Range: data.Range, Points: make([]v1.ResourcesPoint, 0, len(data.Points)), Stale: data.Stale, Disks: make([]v1.DiskItem, 0, len(data.Disks)), DisksAt: data.DisksAt}
	if latest := data.Latest; latest != nil {
		res.CollectedAt = latest.CollectedAt
		res.HostCpuPercent, res.HostMemoryTotal, res.HostMemoryUsed = latest.HostCpuPercent, latest.HostMemoryTotal, latest.HostMemoryUsed
		res.ProcessCpuPercent, res.ProcessMemory = latest.CpuPercent, latest.MemoryBytes
	}
	for _, disk := range data.Disks {
		res.Disks = append(res.Disks, v1.DiskItem(disk))
	}
	for _, point := range data.Points {
		res.Points = append(res.Points, v1.ResourcesPoint{At: point.At, HostCpuPercent: point.HostCpuPercent,
			HostMemoryPercent: point.HostMemoryPercent, HostDiskPercent: point.HostDiskPercent, ProcessCpuPercent: point.CpuPercent,
			ProcessMemory: point.MemoryBytes, Goroutines: point.Goroutines})
	}
	return res, nil
}
