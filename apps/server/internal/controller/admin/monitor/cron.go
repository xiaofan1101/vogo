package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/service"
)

var Cron = cCron{}

type cCron struct{}

// List 获取定时任务列表
func (c *cCron) List(ctx context.Context, req *v1.CronListReq) (res *v1.CronListRes, err error) {
	output, err := service.Cron().List(ctx, mapCronListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCronListOutput(output), nil
}

// Edit 创建或更新定时任务
func (c *cCron) Edit(ctx context.Context, req *v1.CronEditReq) (res *v1.CronEditRes, err error) {
	err = service.Cron().Edit(ctx, mapCronEditInput(req))
	return &v1.CronEditRes{}, err
}

// Delete 删除定时任务
func (c *cCron) Delete(ctx context.Context, req *v1.CronDeleteReq) (res *v1.CronDeleteRes, err error) {
	err = service.Cron().Delete(ctx, req.Ids)
	return &v1.CronDeleteRes{}, err
}

// SetStatus 修改定时任务状态
func (c *cCron) SetStatus(ctx context.Context, req *v1.CronStatusReq) (res *v1.CronStatusRes, err error) {
	err = service.Cron().SetStatus(ctx, req.Id, req.Status)
	return &v1.CronStatusRes{}, err
}

func (c *cCron) RunNow(ctx context.Context, req *v1.CronRunReq) (*v1.CronRunRes, error) {
	return &v1.CronRunRes{}, service.Cron().RunNow(ctx, req.Id)
}
