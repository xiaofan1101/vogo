package alertevent

import (
	"context"

	"vogo/api/admin/jobcenter/alertevent/v1"
)

func (c *ControllerV1) Retry(ctx context.Context, req *v1.RetryReq) (*v1.RetryRes, error) {
	err := c.jobCenterSvc.BatchAlertEventRetry(ctx, req.Ids)
	return &v1.RetryRes{}, err
}
