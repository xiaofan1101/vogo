package message

import (
	"context"

	"vogo/api/admin/bot/message/v1"
)

func (c *ControllerV1) Retry(ctx context.Context, req *v1.RetryReq) (*v1.RetryRes, error) {
	return &v1.RetryRes{}, c.botSvc.RetryMessages(ctx, req.IDs)
}
