package notice

import (
	"context"

	"vogo/api/admin/system/notice/v1"
)

// Resend 补发通知公告
func (c *ControllerV1) Resend(ctx context.Context, req *v1.ResendReq) (res *v1.ResendRes, err error) {
	count, err := c.noticeSvc.Resend(ctx, req.Id)
	return &v1.ResendRes{SendCount: count}, err
}
