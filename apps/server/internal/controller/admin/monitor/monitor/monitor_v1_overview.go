package monitor

import (
	"context"

	"vogo/api/admin/monitor/monitor/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Overview(ctx context.Context, req *v1.OverviewReq) (*v1.OverviewRes, error) {
	output, err := c.monitorSvc.Overview(ctx, &model.MonitorRangeInput{Range: req.Range})
	if err != nil {
		return nil, err
	}
	summary := output.Summary
	return &v1.OverviewRes{Range: output.Range, Since: output.Since, Until: output.Until,
		Summary: v1.MonitorOverviewSummary{RequestCount: summary.RequestCount, ErrorRate: summary.ErrorRate, P95Ms: summary.P95Ms,
			SlowCount: summary.SlowCount, ActiveMemberCount: summary.ActiveMemberCount, OnlineAdminCount: summary.OnlineAdminCount,
			PendingTaskCount: summary.PendingTaskCount, UnavailableServices: summary.UnavailableServices,
			FiringAlertCount: summary.FiringAlertCount, TelemetryDropped: summary.TelemetryDropped}}, nil
}
