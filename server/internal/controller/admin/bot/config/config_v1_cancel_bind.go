package config

import (
	"context"

	"vogo/api/admin/bot/config/v1"
)

func (c *ControllerV1) CancelBind(ctx context.Context, req *v1.CancelBindReq) (*v1.CancelBindRes, error) {
	return &v1.CancelBindRes{}, c.botSvc.CancelBind(ctx, req.ID)
}
