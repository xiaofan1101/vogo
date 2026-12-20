package cron

import (
	"context"

	"vogo/api/admin/monitor/cron/v1"
)

// Delete 删除定时任务
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.cronSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
