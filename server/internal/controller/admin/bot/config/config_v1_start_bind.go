package config

import (
	"context"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/api/admin/bot/config/v1"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) StartBind(ctx context.Context, req *v1.StartBindReq) (*v1.StartBindRes, error) {
	state, err := c.botSvc.StartBind(ctx, toolInput(req.Target))
	if err != nil {
		return nil, err
	}
	return &v1.StartBindRes{ID: state.ID, Code: state.Code, ExpiresAt: viewtime.Format(gtime.New(state.ExpiresAt))}, nil
}
