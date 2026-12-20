package subscriptionorder

import (
	"context"

	"vogo/api/admin/tenant/subscriptionorder/v1"
)

// Cancel 取消待支付的续费申请
func (c *ControllerV1) Cancel(ctx context.Context, req *v1.CancelReq) (res *v1.CancelRes, err error) {
	output, err := c.commerceSvc.TenantRenewalCancel(ctx, req.OrderId)
	if err != nil {
		return nil, err
	}
	return &v1.CancelRes{OrderId: output.OrderId, Status: output.Status}, nil
}
