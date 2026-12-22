package subscriptionorder

import (
	"context"

	"vogo/api/admin/tenant/subscriptionorder/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

// GetList 查看本租户的订单
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "subscription", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.commerceSvc.TenantOrderList(ctx, &model.TenantOwnOrderListInput{Page: req.Page, PageSize: req.PageSize, Status: req.Status})
	if err != nil {
		return nil, err
	}
	return subscriptionOrderListResponse(ctx, output), nil
}
