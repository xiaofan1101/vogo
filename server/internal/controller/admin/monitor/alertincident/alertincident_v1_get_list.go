package alertincident

import (
	"context"

	"vogo/api/admin/monitor/alertincident/v1"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	output, err := c.monitorSvc.AlertIncidentList(ctx, &model.MonitorAlertIncidentListInput{Page: req.Page, PageSize: req.PageSize,
		Status: req.Status, Metric: req.Metric, RuleId: req.RuleId})
	if err != nil {
		return nil, err
	}
	items := make([]v1.MonitorAlertIncidentItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, mapMonitorAlertIncident(item))
	}
	return &v1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}
