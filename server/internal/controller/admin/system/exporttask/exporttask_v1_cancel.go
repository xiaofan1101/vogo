package exporttask

import (
	"context"

	"vogo/api/admin/system/exporttask/v1"
)

func (c *ControllerV1) Cancel(ctx context.Context, req *v1.CancelReq) (*v1.CancelRes, error) {
	return &v1.CancelRes{}, c.exportTaskSvc.BatchCancel(ctx, req.Ids, req.PendingOnly)
}
