package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

// Create 新增租户
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	output, err := c.tenantSvc.Create(ctx, tenantCreateInput(req))
	if err != nil {
		return nil, err
	}
	return tenantCreateResponse(output), nil
}
