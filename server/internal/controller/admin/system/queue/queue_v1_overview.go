package queue

import (
	"context"

	"vogo/api/admin/system/queue/v1"
)

func (c *ControllerV1) Overview(ctx context.Context, _ *v1.OverviewReq) (*v1.OverviewRes, error) {
	output, err := c.queueOpsSvc.Overview(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.OverviewItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.OverviewItem{Queue: item.Queue, Total: item.Total,
			Pending: item.Pending, Processing: item.Processing, Failed: item.Failed,
			OldestPendingSeconds: item.OldestPendingSeconds, LatestError: item.LatestError})
	}
	return &v1.OverviewRes{Items: items}, nil
}
