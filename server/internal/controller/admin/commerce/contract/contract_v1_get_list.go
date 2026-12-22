package contract

import (
	"context"

	"vogo/api/admin/commerce/contract/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantContract", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.commerceSvc.ContractList(ctx, &model.CommerceContractListInput{
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	return ContractListResponse(output), nil
}
