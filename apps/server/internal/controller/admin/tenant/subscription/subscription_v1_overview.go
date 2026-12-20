package subscription

import (
	"context"

	"vogo/api/admin/tenant/subscription/v1"
)

// Overview 查看本租户的套餐、到期和配额
func (c *ControllerV1) Overview(ctx context.Context, req *v1.OverviewReq) (res *v1.OverviewRes, err error) {
	output, err := c.tenantSubscriptionSvc.Overview(ctx)
	if err != nil {
		return nil, err
	}
	return subscriptionOverviewResponse(output), nil
}
