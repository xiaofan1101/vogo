package config

import (
	"context"

	"vogo/api/admin/system/config/v1"
	"vogo/internal/library/bizctx"
	systemconfig "vogo/internal/service/system/config"
)

func (c *ControllerV1) SecuritySettings(ctx context.Context, req *v1.SecuritySettingsReq) (res *v1.SecuritySettingsRes, err error) {
	settings, err := c.configSvc.PageSettings(ctx, req.Section)
	if err != nil {
		return nil, err
	}
	res = &v1.SecuritySettingsRes{Items: mapSettings(settings)}
	if req.Section == systemconfig.AllowlistPage || req.Section == systemconfig.BlocklistPage {
		res.ClientIP = bizctx.ClientIP(ctx)
	}
	return res, nil
}
