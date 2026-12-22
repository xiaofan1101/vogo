package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

// Status 修改租户状态
func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	err = c.tenantSvc.SetStatus(ctx, req.Id, req.Status)
	return &v1.StatusRes{}, err
}
