package requests

import (
	"context"

	"vogo/api/admin/monitor/requests/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) SlowRoutes(ctx context.Context, req *v1.SlowRoutesReq) (*v1.SlowRoutesRes, error) {
	output, err := c.monitorSvc.SlowRoutes(ctx, &model.MonitorRangeInput{Range: req.Range})
	if err != nil {
		return nil, err
	}
	items := make([]v1.MonitorSlowRouteItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.MonitorSlowRouteItem{Method: item.Method, Route: item.Route, RequestCount: item.RequestCount,
			SlowCount: item.SlowCount, AverageMs: item.AverageMs, MaximumMs: item.MaximumMs, P95Ms: item.P95Ms})
	}
	return &v1.SlowRoutesRes{Items: items}, nil
}
