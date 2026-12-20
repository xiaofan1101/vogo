package backup

import (
	"context"

	"vogo/api/admin/tenant/backup/v1"
)

func (c *ControllerV1) Restore(ctx context.Context, req *v1.RestoreReq) (res *v1.RestoreRes, err error) {
	output, err := c.tenantBackupSvc.Restore(ctx, tenantBackupRestoreInput(req))
	if err != nil {
		return nil, err
	}
	return tenantBackupRestoreResponse(output), nil
}
