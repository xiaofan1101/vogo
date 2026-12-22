package alertrule

import (
	"context"

	"vogo/api/admin/monitor/alertrule/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	return &v1.DeleteRes{}, c.monitorSvc.AlertRuleDelete(ctx, req.Ids)
}
