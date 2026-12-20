package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

// Update 修改租户
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	output, err := c.tenantSvc.Update(ctx, tenantUpdateInput(req))
	if err != nil {
		return nil, err
	}
	return tenantUpdateResponse(output), nil
}
