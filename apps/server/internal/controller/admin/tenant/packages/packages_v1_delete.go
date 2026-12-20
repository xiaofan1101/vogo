package packages

import (
	"context"

	"vogo/api/admin/tenant/packages/v1"
)

// Delete 删除套餐
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.tenantPackageSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
