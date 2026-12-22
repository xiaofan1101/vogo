package alertevent

import (
	"context"

	"vogo/api/admin/jobcenter/alertevent/v1"
)

func (c *ControllerV1) Cancel(ctx context.Context, req *v1.CancelReq) (*v1.CancelRes, error) {
	err := c.jobCenterSvc.AlertEventCancel(ctx, req.Ids, req.PendingOnly)
	return &v1.CancelRes{}, err
}
