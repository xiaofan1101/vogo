package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

// Renew 租户续费
func (c *ControllerV1) Renew(ctx context.Context, req *v1.RenewReq) (res *v1.RenewRes, err error) {
	output, err := c.tenantSvc.Renew(ctx, tenantRenewInput(req))
	if err != nil {
		return nil, err
	}
	return tenantRenewResponse(output), nil
}
