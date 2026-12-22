package subscription

import (
	"context"

	"vogo/api/admin/tenant/subscription/v1"
)

// Renew 申请续费
func (c *ControllerV1) Renew(ctx context.Context, req *v1.RenewReq) (res *v1.RenewRes, err error) {
	output, err := c.commerceSvc.TenantRenewalCreate(ctx, req.Months)
	if err != nil {
		return nil, err
	}
	return &v1.RenewRes{OrderId: output.OrderId, OrderNo: output.OrderNo, AmountCents: output.AmountCents, Months: output.Months}, nil
}
