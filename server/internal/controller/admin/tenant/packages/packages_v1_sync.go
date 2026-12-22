package packages

import (
	"context"

	"vogo/api/admin/tenant/packages/v1"
)

// Sync 同步套餐菜单到关联租户
func (c *ControllerV1) Sync(ctx context.Context, req *v1.SyncReq) (res *v1.SyncRes, err error) {
	output, err := c.tenantPackageSvc.Sync(ctx, tenantPackageSyncInput(req))
	if err != nil {
		return nil, err
	}
	return tenantPackageSyncResponse(output), nil
}
