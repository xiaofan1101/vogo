package online

import (
	"context"

	"vogo/api/admin/monitor/online/v1"
)

// Kick 踢出在线用户
func (c *ControllerV1) Kick(ctx context.Context, req *v1.KickReq) (res *v1.KickRes, err error) {
	err = c.onlineSvc.Kick(ctx, req.UserIds)
	return &v1.KickRes{}, err
}
