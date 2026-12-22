package order

import (
	"context"

	"vogo/api/admin/commerce/order/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantOrder", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.commerceSvc.OrderList(ctx, &model.CommerceOrderListInput{
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId, Status: req.Status, OrderNo: req.OrderNo,
	})
	if err != nil {
		return nil, err
	}
	return OrderListResponse(ctx, output), nil
}
