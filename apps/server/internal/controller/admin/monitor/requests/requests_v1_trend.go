package requests

import (
	"context"

	"vogo/api/admin/monitor/requests/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Trend(ctx context.Context, req *v1.TrendReq) (*v1.TrendRes, error) {
	output, err := c.monitorSvc.RequestTrend(ctx, &model.MonitorRangeInput{Range: req.Range})
	if err != nil {
		return nil, err
	}
	items := make([]v1.MonitorRequestTrendItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.MonitorRequestTrendItem{At: item.At, RequestCount: item.RequestCount, ErrorCount: item.ErrorCount,
			ErrorRate: item.ErrorRate, AverageMs: item.AverageMs, P95Ms: item.P95Ms})
	}
	return &v1.TrendRes{Range: output.Range, Items: items}, nil
}
