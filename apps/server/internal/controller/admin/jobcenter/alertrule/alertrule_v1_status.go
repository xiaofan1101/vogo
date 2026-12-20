package alertrule

import (
	"context"

	"vogo/api/admin/jobcenter/alertrule/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	err := c.jobCenterSvc.AlertRuleStatus(ctx, req.Ids, req.Enabled)
	return &v1.StatusRes{}, err
}
