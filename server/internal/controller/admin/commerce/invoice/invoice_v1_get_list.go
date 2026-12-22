package invoice

import (
	"context"

	"vogo/api/admin/commerce/invoice/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantInvoice", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.commerceSvc.InvoiceList(ctx, &model.CommerceInvoiceListInput{
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	return InvoiceListResponse(output), nil
}
