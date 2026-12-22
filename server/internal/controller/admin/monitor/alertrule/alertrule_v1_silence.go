package alertrule

import (
	"context"

	"vogo/api/admin/monitor/alertrule/v1"
)

func (c *ControllerV1) Silence(ctx context.Context, req *v1.SilenceReq) (*v1.SilenceRes, error) {
	return &v1.SilenceRes{}, c.monitorSvc.AlertRuleSilence(ctx, req.Ids, req.Until)
}
