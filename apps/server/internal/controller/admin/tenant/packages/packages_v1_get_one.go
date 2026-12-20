package packages

import (
	"context"

	"vogo/api/admin/tenant/packages/v1"
)

// GetOne 获取套餐详情
func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error) {
	output, err := c.tenantPackageSvc.Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return tenantPackageDetailResponse(output), nil
}
