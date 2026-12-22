package provision

import (
	"context"

	"vogo/api/admin/tenant/provision/v1"
)

// Cancel 取消创建租户
func (c *ControllerV1) Cancel(ctx context.Context, req *v1.CancelReq) (res *v1.CancelRes, err error) {
	err = c.tenantSvc.CancelProvision(ctx, req.Id)
	return &v1.CancelRes{}, err
}
