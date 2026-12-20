package alertrule

import (
	"context"

	"vogo/api/admin/monitor/alertrule/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	return &v1.StatusRes{}, c.monitorSvc.AlertRuleStatus(ctx, req.Ids, req.Status)
}
