package queue

import (
	"context"

	"vogo/api/admin/system/queue/v1"
)

func (c *ControllerV1) Cancel(ctx context.Context, req *v1.CancelReq) (*v1.CancelRes, error) {
	return &v1.CancelRes{}, c.queueOpsSvc.Cancel(ctx, req.Queue, req.Ids, req.PendingOnly)
}
