package order

import (
	"context"

	"vogo/api/admin/commerce/order/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	output, err := c.commerceSvc.OrderCreate(ctx, &model.CommerceOrderCreateInput{
		TenantId: req.TenantId, PackageId: req.PackageId, Months: req.Months,
		UnitAmountCents: req.UnitAmountCents, Currency: req.Currency, Subject: req.Subject,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: output.Id, OrderNo: output.OrderNo, AmountCents: output.AmountCents}, nil
}
