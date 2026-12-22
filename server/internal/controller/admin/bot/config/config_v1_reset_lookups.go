package config

import (
	"context"

	"vogo/api/admin/bot/config/v1"
)

func (c *ControllerV1) ResetLookups(ctx context.Context, req *v1.ResetLookupsReq) (*v1.ResetLookupsRes, error) {
	return &v1.ResetLookupsRes{}, c.botSvc.ResetLookups(ctx, toolInput(req.Target))
}
