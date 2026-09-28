package tenant

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/tenant"
	tenantbackup "vogo/internal/service/tenant/backup"
)

var TenantBackup = cTenantBackup{}

type cTenantBackup struct{}

func (c *cTenantBackup) List(ctx context.Context, req *v1.TenantBackupListReq) (res *v1.TenantBackupListRes, err error) {
	output, err := tenantbackup.TenantBackup().List(ctx, tenantBackupListInput(req))
	if err != nil {
		return nil, err
	}
	return tenantBackupListResponse(output), nil
}

func (c *cTenantBackup) Export(ctx context.Context, req *v1.TenantBackupExportReq) (res *v1.TenantBackupExportRes, err error) {
	output, err := tenantbackup.TenantBackup().Export(ctx, tenantBackupExportInput(req))
	if err != nil {
		return nil, err
	}
	return tenantBackupExportResponse(output), nil
}

func (c *cTenantBackup) Restore(ctx context.Context, req *v1.TenantBackupRestoreReq) (res *v1.TenantBackupRestoreRes, err error) {
	output, err := tenantbackup.TenantBackup().Restore(ctx, tenantBackupRestoreInput(req))
	if err != nil {
		return nil, err
	}
	return tenantBackupRestoreResponse(output), nil
}

func (c *cTenantBackup) Download(ctx context.Context, req *v1.TenantBackupDownloadReq) (res *v1.TenantBackupDownloadRes, err error) {
	file, err := tenantbackup.TenantBackup().Download(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	r := ghttp.RequestFromCtx(ctx)
	if file.Url != "" {
		r.Response.RedirectTo(file.Url)
		return nil, nil
	}
	r.Response.ServeFileDownload(file.Path, file.FileName)
	return nil, nil
}
