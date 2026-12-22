package backup

import (
	"context"

	"vogo/api/admin/tenant/backup/v1"
	"vogo/internal/library/listfilter"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantBackup", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.tenantBackupSvc.List(ctx, tenantBackupListInput(req))
	if err != nil {
		return nil, err
	}
	return TenantBackupListResponse(output), nil
}
