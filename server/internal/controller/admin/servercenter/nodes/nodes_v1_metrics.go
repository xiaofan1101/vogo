package nodes

import (
	"context"

	"vogo/api/admin/servercenter/nodes/v1"
	adminservercenterctrl "vogo/internal/controller/admin/servercenter"
	servercenterservice "vogo/internal/service/servercenter"
)

// Metrics Server 节点的资源情况
func (c *ControllerV1) Metrics(ctx context.Context, req *v1.MetricsReq) (*v1.MetricsRes, error) {
	data, err := servercenterservice.NodeMetrics(ctx, req.NodeId, req.InstanceId, req.Range)
	if err != nil {
		return nil, err
	}
	res := &v1.MetricsRes{Range: data.Range, Items: make([]v1.MetricsPoint, 0, len(data.Items)), Stale: data.Stale,
		Disks: make([]v1.DiskItem, 0, len(data.Disks))}
	if data.DisksAt != nil {
		res.DisksAt = adminservercenterctrl.FormatTime(*data.DisksAt)
	}
	for _, disk := range data.Disks {
		res.Disks = append(res.Disks, v1.DiskItem(disk))
	}
	if data.Latest != nil {
		latest := v1.MetricsSample(*data.Latest)
		res.Latest = &latest
	}
	for _, point := range data.Items {
		res.Items = append(res.Items, v1.MetricsPoint(point))
	}
	return res, nil
}
