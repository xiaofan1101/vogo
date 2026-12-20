package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

// Delete 删除租户
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.tenantSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
