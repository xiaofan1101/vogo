package tenant

import (
	"context"

	"vogo/api/admin/tenant/tenant/v1"
)

// Stats 获取租户统计
func (c *ControllerV1) Stats(ctx context.Context, req *v1.StatsReq) (res *v1.StatsRes, err error) {
	output, err := c.tenantRuntimeSvc.Stats(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return tenantStatsResponse(output), nil
}
