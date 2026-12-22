package config

import (
	"context"

	"vogo/api/admin/bot/config/v1"
)

func (c *ControllerV1) Check(ctx context.Context, req *v1.CheckReq) (*v1.CheckRes, error) {
	return &v1.CheckRes{}, c.botSvc.Check(ctx, toolInput(req.Target))
}
