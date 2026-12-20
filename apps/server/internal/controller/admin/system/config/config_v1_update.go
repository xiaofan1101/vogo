package config

import (
	"context"

	systemconfig "vogo/internal/service/system/config"

	"vogo/api/admin/system/config/v1"

	"vogo/internal/model"
)

// Update 保存系统配置
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	in := model.ConfigUpdateInput{Values: req.Values, Reset: req.Reset}
	err = c.configSvc.SavePage(ctx, systemconfig.SystemPage, in)
	return &v1.UpdateRes{}, err
}
