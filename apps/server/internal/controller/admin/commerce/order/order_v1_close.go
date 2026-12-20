package order

import (
	"context"

	"vogo/api/admin/commerce/order/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Close(ctx context.Context, req *v1.CloseReq) (res *v1.CloseRes, err error) {
	output, err := c.commerceSvc.OrderClose(ctx, &model.CommerceOrderCloseInput{OrderId: req.OrderId})
	if err != nil {
		return nil, err
	}
	return &v1.CloseRes{OrderId: output.OrderId, Status: output.Status, ExpireAt: output.ExpireAt}, nil
}
