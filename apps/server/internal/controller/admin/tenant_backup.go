package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var TenantBackup = cTenantBackup{}

type cTenantBackup struct{}

func (c *cTenantBackup) List(ctx context.Context, req *v1.TenantBackupListReq) (res *v1.TenantBackupListRes, err error) {
	return service.TenantBackup().List(ctx, req)
}

func (c *cTenantBackup) Export(ctx context.Context, req *v1.TenantBackupExportReq) (res *v1.TenantBackupExportRes, err error) {
	return service.TenantBackup().Export(ctx, req)
}

func (c *cTenantBackup) Restore(ctx context.Context, req *v1.TenantBackupRestoreReq) (res *v1.TenantBackupRestoreRes, err error) {
	return service.TenantBackup().Restore(ctx, req)
}
