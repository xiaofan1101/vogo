package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
	"vogo/internal/library/listfilter"
)

// GetList 获取租户列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenant", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.tenantSvc.List(ctx, tenantListInput(req))
	if err != nil {
		return nil, err
	}
	return TenantListResponse(output), nil
}
