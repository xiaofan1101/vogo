package packages

import (
	"context"

	"vogo/api/admin/tenant/packages/v1"
)

// Create 新增套餐
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	err = c.tenantPackageSvc.Create(ctx, tenantPackageCreateInput(req))
	return &v1.CreateRes{}, err
}
