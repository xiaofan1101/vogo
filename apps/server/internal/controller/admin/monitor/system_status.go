package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/service"
)

var SystemStatus = cSystemStatus{}

type cSystemStatus struct{}

func (c *cSystemStatus) CronLogList(ctx context.Context, req *v1.SystemCronLogListReq) (res *v1.SystemCronLogListRes, err error) {
	return service.SystemStatus().CronLogList(ctx, req)
}

func (c *cSystemStatus) MigrationList(ctx context.Context, req *v1.SystemMigrationListReq) (res *v1.SystemMigrationListRes, err error) {
	return service.SystemStatus().MigrationList(ctx, req)
}

func (c *cSystemStatus) Storage(ctx context.Context, req *v1.SystemStorageReq) (res *v1.SystemStorageRes, err error) {
	return service.SystemStatus().Storage(ctx)
}
