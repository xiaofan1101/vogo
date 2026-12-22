package cron

import (
	"context"

	"vogo/api/admin/monitor/cron/v1"
)

func (c *ControllerV1) Run(ctx context.Context, req *v1.RunReq) (*v1.RunRes, error) {
	return &v1.RunRes{}, c.cronSvc.RunNow(ctx, req.Id, req.RequestId)
}
