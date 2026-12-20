package cron

import (
	"context"

	"vogo/api/admin/monitor/cron/v1"
)

// Create 新增定时任务
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	err = c.cronSvc.Create(ctx, mapCronCreateInput(req))
	return &v1.CreateRes{}, err
}
