package refund

import (
	"context"

	"vogo/api/admin/commerce/refund/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantRefund", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.commerceSvc.RefundList(ctx, &model.CommerceRefundListInput{
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId, OrderId: req.OrderId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	return RefundListResponse(ctx, output), nil
}
