package backup

import (
	"context"

	"vogo/api/admin/tenant/backup/v1"
)

func (c *ControllerV1) Export(ctx context.Context, req *v1.ExportReq) (res *v1.ExportRes, err error) {
	output, err := c.tenantBackupSvc.Export(ctx, tenantBackupExportInput(req))
	if err != nil {
		return nil, err
	}
	return tenantBackupExportResponse(output), nil
}
