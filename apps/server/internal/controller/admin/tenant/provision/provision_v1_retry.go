package provision

import (
	"context"

	"vogo/api/admin/tenant/provision/v1"
)

// Retry 重试创建失败的租户
func (c *ControllerV1) Retry(ctx context.Context, req *v1.RetryReq) (res *v1.RetryRes, err error) {
	err = c.tenantSvc.RetryProvision(ctx, req.Id)
	return &v1.RetryRes{}, err
}
