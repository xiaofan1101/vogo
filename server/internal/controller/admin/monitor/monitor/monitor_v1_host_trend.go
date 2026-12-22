package monitor

import (
	"context"

	"vogo/api/admin/monitor/monitor/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) HostTrend(ctx context.Context, req *v1.HostTrendReq) (*v1.HostTrendRes, error) {
	output, err := c.monitorSvc.HostTrend(ctx, &model.MonitorRangeInput{Range: req.Range})
	if err != nil {
		return nil, err
	}
	return &v1.HostTrendRes{Range: output.Range, Items: hostSampleItems(output.Items)}, nil
}

func hostSampleItems(source []model.MonitorHostTrendItem) []v1.MonitorHostTrendItem {
	items := make([]v1.MonitorHostTrendItem, 0, len(source))
	for _, item := range source {
		items = append(items, v1.MonitorHostTrendItem{At: item.At, InstanceId: item.InstanceId, Available: item.Available,
			CpuPercent: item.CpuPercent, MemoryPercent: item.MemoryPercent, DiskPercent: item.DiskPercent,
			ProcessCpuPercent: item.ProcessCpuPercent, ProcessMemory: item.ProcessMemory,
			DatabaseAvailable: item.DatabaseAvailable, RedisAvailable: item.RedisAvailable, Message: item.Message})
	}
	return items
}
