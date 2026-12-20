package provision

import (
	"context"

	"vogo/api/admin/tenant/provision/v1"
)

// GetList 获取创建中和创建失败的租户
func (c *ControllerV1) GetList(ctx context.Context, _ *v1.GetListReq) (res *v1.GetListRes, err error) {
	output, err := c.tenantSvc.ListProvisions(ctx)
	if err != nil {
		return nil, err
	}
	return tenantProvisionListResponse(output), nil
}
