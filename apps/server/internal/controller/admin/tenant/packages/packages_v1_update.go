package packages

import (
	"context"

	"vogo/api/admin/tenant/packages/v1"
)

// Update 修改套餐
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.tenantPackageSvc.Update(ctx, tenantPackageUpdateInput(req))
	return &v1.UpdateRes{}, err
}
