package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var Ops = cOps{}

type cOps struct{}

func (c *cOps) CronLogList(ctx context.Context, req *v1.OpsCronLogListReq) (res *v1.OpsCronLogListRes, err error) {
	return service.Ops().CronLogList(ctx, req)
}

func (c *cOps) MigrationList(ctx context.Context, req *v1.OpsMigrationListReq) (res *v1.OpsMigrationListRes, err error) {
	return service.Ops().MigrationList(ctx, req)
}

func (c *cOps) Storage(ctx context.Context, req *v1.OpsStorageReq) (res *v1.OpsStorageRes, err error) {
	return service.Ops().Storage(ctx)
}
