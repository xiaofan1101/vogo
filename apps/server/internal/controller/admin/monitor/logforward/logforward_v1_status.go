package logforward

import (
	"context"

	"vogo/api/admin/monitor/logforward/v1"
)

// Status 启用或停用日志外发目标
func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	return &v1.StatusRes{}, c.logForwardSvc.BatchSetEnabled(ctx, req.Ids, req.Enabled)
}
