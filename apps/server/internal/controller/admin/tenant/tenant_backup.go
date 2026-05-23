package tenant

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/tenant"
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

func (c *cTenantBackup) Download(ctx context.Context, req *v1.TenantBackupDownloadReq) (res *v1.TenantBackupDownloadRes, err error) {
	file, err := service.TenantBackup().Download(ctx, req.Id)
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
