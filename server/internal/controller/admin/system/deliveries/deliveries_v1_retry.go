package deliveries

import (
	"context"

	"vogo/api/admin/system/deliveries/v1"
)

func (c *ControllerV1) Retry(ctx context.Context, req *v1.RetryReq) (*v1.RetryRes, error) {
	return &v1.RetryRes{}, c.notificationCenterSvc.BatchRetry(ctx, req.Ids)
}
