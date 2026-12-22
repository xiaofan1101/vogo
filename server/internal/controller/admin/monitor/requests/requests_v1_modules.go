package requests

import (
	"context"

	"vogo/api/admin/monitor/requests/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Modules(ctx context.Context, req *v1.ModulesReq) (*v1.ModulesRes, error) {
	output, err := c.monitorSvc.RequestModules(ctx, &model.MonitorRangeInput{Range: req.Range})
	if err != nil {
		return nil, err
	}
	items := make([]v1.MonitorModuleItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.MonitorModuleItem{Module: item.Module, RequestCount: item.RequestCount, ErrorCount: item.ErrorCount,
			ErrorRate: item.ErrorRate, AverageMs: item.AverageMs, P95Ms: item.P95Ms})
	}
	return &v1.ModulesRes{Items: items}, nil
}
