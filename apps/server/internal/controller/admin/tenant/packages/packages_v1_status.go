package packages

import (
	"context"

	"vogo/api/admin/tenant/packages/v1"
)

// Status 修改套餐状态
func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	err = c.tenantPackageSvc.SetStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
