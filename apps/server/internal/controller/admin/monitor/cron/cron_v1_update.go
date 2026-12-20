package cron

import (
	"context"

	"vogo/api/admin/monitor/cron/v1"
)

// Update 修改定时任务
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.cronSvc.Update(ctx, mapCronUpdateInput(req))
	return &v1.UpdateRes{}, err
}
