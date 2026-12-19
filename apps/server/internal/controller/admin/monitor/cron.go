package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	cronservice "vogo/internal/service/monitor/cron"
	"vogo/internal/service/monitor/cron/logquery"
)

var Cron = cCron{}

type cCron struct{}

// List 获取定时任务列表
func (c *cCron) List(ctx context.Context, req *v1.CronListReq) (res *v1.CronListRes, err error) {
	output, err := cronservice.Cron().List(ctx, mapCronListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCronListOutput(output), nil
}

// Edit 创建或更新定时任务
func (c *cCron) Edit(ctx context.Context, req *v1.CronEditReq) (res *v1.CronEditRes, err error) {
	err = cronservice.Cron().Edit(ctx, mapCronEditInput(req))
	return &v1.CronEditRes{}, err
}

// Delete 删除定时任务
func (c *cCron) Delete(ctx context.Context, req *v1.CronDeleteReq) (res *v1.CronDeleteRes, err error) {
	err = cronservice.Cron().Delete(ctx, req.Ids)
	return &v1.CronDeleteRes{}, err
}

// SetStatus 修改定时任务状态
func (c *cCron) SetStatus(ctx context.Context, req *v1.CronStatusReq) (res *v1.CronStatusRes, err error) {
	err = cronservice.Cron().SetStatus(ctx, req.Ids, req.Status)
	return &v1.CronStatusRes{}, err
}

func (c *cCron) RunNow(ctx context.Context, req *v1.CronRunReq) (*v1.CronRunRes, error) {
	return &v1.CronRunRes{}, cronservice.Cron().RunNow(ctx, req.Id, req.RequestId)
}

func (c *cCron) LogList(ctx context.Context, req *v1.CronLogListReq) (*v1.CronLogListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "cronLog", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := logquery.List(ctx, mapCronLogListInput(req))
	if err != nil {
		return nil, err
	}
	return mapCronLogListOutput(output), nil
}

func (c *cCron) LogDetail(ctx context.Context, req *v1.CronLogDetailReq) (*v1.CronLogDetailRes, error) {
	item, err := cronservice.Cron().LogDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.CronLogDetailRes{Item: mapCronLogItem(*item)}, nil
}

func (c *cCron) LogRetry(ctx context.Context, req *v1.CronLogRetryReq) (*v1.CronLogRetryRes, error) {
	return &v1.CronLogRetryRes{}, cronservice.Cron().RetryLog(ctx, req.Id)
}

// Handlers 获取可选的调用目标
func (c *cCron) Handlers(ctx context.Context, req *v1.CronHandlersReq) (*v1.CronHandlersRes, error) {
	return &v1.CronHandlersRes{Items: cronservice.CronEngine().Handlers(bizctx.TenantIDOrDefault(ctx))}, nil
}

// Preview 预览 Cron 表达式接下来的触发时间
func (c *cCron) Preview(ctx context.Context, req *v1.CronPreviewReq) (*v1.CronPreviewRes, error) {
	times, valid := cronservice.Cron().Preview(req.Expression)
	return &v1.CronPreviewRes{Valid: valid, Times: times}, nil
}

// LogConfirm 人工确认结果未知的执行
func (c *cCron) LogConfirm(ctx context.Context, req *v1.CronLogConfirmReq) (*v1.CronLogConfirmRes, error) {
	return &v1.CronLogConfirmRes{}, cronservice.Cron().BatchConfirmLog(ctx, req.Ids, req.Result == "succeeded", req.Remark)
}
