package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/service"
)

var SystemStatus = cSystemStatus{}

type cSystemStatus struct{}

func (c *cSystemStatus) CronLogList(ctx context.Context, req *v1.SystemCronLogListReq) (res *v1.SystemCronLogListRes, err error) {
	output, err := service.SystemStatus().CronLogList(ctx, mapSystemCronLogListInput(req))
	if err != nil {
		return nil, err
	}
	return mapSystemCronLogListOutput(output), nil
}

func (c *cSystemStatus) CronLogDetail(ctx context.Context, req *v1.SystemCronLogDetailReq) (*v1.SystemCronLogDetailRes, error) {
	item, err := service.SystemStatus().CronLogDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.SystemCronLogDetailRes{Item: mapSystemCronLogItem(*item)}, nil
}

func (c *cSystemStatus) CronLogRetry(ctx context.Context, req *v1.SystemCronLogRetryReq) (*v1.SystemCronLogRetryRes, error) {
	return &v1.SystemCronLogRetryRes{}, service.SystemStatus().RetryCronLog(ctx, req.Id)
}

func (c *cSystemStatus) CronLogClear(ctx context.Context, req *v1.SystemCronLogClearReq) (*v1.SystemCronLogClearRes, error) {
	return &v1.SystemCronLogClearRes{}, service.SystemStatus().ClearCronLogs(ctx, req.Ids)
}

func (c *cSystemStatus) MigrationList(ctx context.Context, req *v1.SystemMigrationListReq) (res *v1.SystemMigrationListRes, err error) {
	output, err := service.SystemStatus().MigrationList(ctx, mapSystemMigrationListInput(req))
	if err != nil {
		return nil, err
	}
	return mapSystemMigrationListOutput(output), nil
}

func (c *cSystemStatus) Storage(ctx context.Context, req *v1.SystemStorageReq) (res *v1.SystemStorageRes, err error) {
	output, err := service.SystemStatus().Storage(ctx)
	if err != nil {
		return nil, err
	}
	return mapSystemStorageOutput(output), nil
}
