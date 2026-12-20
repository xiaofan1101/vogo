package cron

import (
	"context"

	"vogo/api/admin/monitor/cron/v1"
	"vogo/internal/library/bizctx"
)

// Handlers 获取可选的调用目标
func (c *ControllerV1) Handlers(ctx context.Context, req *v1.HandlersReq) (*v1.HandlersRes, error) {
	return &v1.HandlersRes{Items: c.cronEngineSvc.Handlers(bizctx.TenantIDOrDefault(ctx))}, nil
}
