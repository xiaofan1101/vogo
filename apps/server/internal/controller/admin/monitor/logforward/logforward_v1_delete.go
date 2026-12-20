package logforward

import (
	"context"

	"vogo/api/admin/monitor/logforward/v1"
)

// Delete 删除日志外发目标
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	return &v1.DeleteRes{}, c.logForwardSvc.Delete(ctx, req.Id)
}
