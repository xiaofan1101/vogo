package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	systemservice "vogo/internal/service/system"
)

var Online = cOnline{}

type cOnline struct{}

// List 获取在线用户列表
func (c *cOnline) List(ctx context.Context, req *v1.OnlineListReq) (res *v1.OnlineListRes, err error) {
	output, err := systemservice.Online().List(ctx)
	if err != nil {
		return nil, err
	}
	return mapOnlineListOutput(output), nil
}

// Kick 踢出在线用户
func (c *cOnline) Kick(ctx context.Context, req *v1.OnlineKickReq) (res *v1.OnlineKickRes, err error) {
	err = systemservice.Online().Kick(ctx, req.UserId)
	return &v1.OnlineKickRes{}, err
}
