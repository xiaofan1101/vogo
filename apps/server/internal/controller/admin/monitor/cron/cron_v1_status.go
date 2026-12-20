package cron

import (
	"context"

	"vogo/api/admin/monitor/cron/v1"
)

// Status 修改定时任务状态
func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	err = c.cronSvc.SetStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
