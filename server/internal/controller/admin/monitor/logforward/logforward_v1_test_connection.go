package logforward

import (
	"context"

	"vogo/api/admin/monitor/logforward/v1"
)

// TestConnection 测试日志外发目标
func (c *ControllerV1) TestConnection(ctx context.Context, req *v1.TestConnectionReq) (*v1.TestConnectionRes, error) {
	return &v1.TestConnectionRes{}, c.logForwardSvc.Test(ctx, req.Id)
}
