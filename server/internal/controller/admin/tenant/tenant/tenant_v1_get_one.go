package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

// GetOne 获取租户详情
func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error) {
	output, err := c.tenantSvc.Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return tenantDetailResponse(output), nil
}
