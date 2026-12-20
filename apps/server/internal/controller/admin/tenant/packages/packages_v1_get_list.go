package packages

import (
	"context"

	"vogo/api/admin/tenant/packages/v1"
	"vogo/internal/library/listfilter"
)

// GetList 获取套餐列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantPackage", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.tenantPackageSvc.List(ctx, tenantPackageListInput(req))
	if err != nil {
		return nil, err
	}
	return TenantPackageListResponse(output), nil
}
