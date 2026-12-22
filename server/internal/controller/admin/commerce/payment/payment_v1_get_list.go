package payment

import (
	"context"

	"vogo/api/admin/commerce/payment/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantPayment", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.commerceSvc.PaymentList(ctx, &model.CommercePaymentListInput{
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId, OrderId: req.OrderId, Provider: req.Provider,
	})
	if err != nil {
		return nil, err
	}
	return PaymentListResponse(ctx, output), nil
}
