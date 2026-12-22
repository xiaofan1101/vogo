package alertrule

import (
	"context"

	"vogo/api/admin/monitor/alertrule/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	output, err := c.monitorSvc.AlertRuleList(ctx, &model.MonitorAlertRuleListInput{Page: req.Page, PageSize: req.PageSize,
		Status: req.Status, Metric: req.Metric, Name: req.Name})
	if err != nil {
		return nil, err
	}
	items := make([]v1.MonitorAlertRuleItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, mapMonitorAlertRule(item))
	}
	return &v1.GetListRes{Items: items, Total: output.Total}, nil
}
