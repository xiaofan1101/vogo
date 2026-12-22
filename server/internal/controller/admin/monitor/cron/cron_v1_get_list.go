package cron

import (
	"context"

	"vogo/api/admin/monitor/cron/v1"
)

// GetList 获取定时任务列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	output, err := c.cronSvc.List(ctx, mapCronListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCronListOutput(output), nil
}
