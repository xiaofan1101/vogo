package order

import (
	"context"

	"vogo/api/admin/commerce/order/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Pay(ctx context.Context, req *v1.PayReq) (res *v1.PayRes, err error) {
	output, err := c.commerceSvc.OrderPay(ctx, &model.CommerceOrderPayInput{
		OrderId: req.OrderId, Provider: req.Provider, VoucherNo: req.VoucherNo, Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return orderPayResponse(output), nil
}
