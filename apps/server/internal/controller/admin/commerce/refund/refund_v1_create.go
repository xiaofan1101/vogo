package refund

import (
	"context"

	"vogo/api/admin/commerce/refund/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	output, err := c.commerceSvc.RefundCreate(ctx, &model.CommerceRefundCreateInput{
		RequestId: req.RequestId, OrderId: req.OrderId, AmountCents: req.AmountCents, Reason: req.Reason,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: output.Id, Status: output.Status}, nil
}
