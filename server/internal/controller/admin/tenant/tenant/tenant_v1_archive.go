package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

// Archive 删除前归档
func (c *ControllerV1) Archive(ctx context.Context, req *v1.ArchiveReq) (res *v1.ArchiveRes, err error) {
	backupId, err := c.tenantSvc.Archive(ctx, req.Id)
	return &v1.ArchiveRes{BackupId: backupId}, err
}
