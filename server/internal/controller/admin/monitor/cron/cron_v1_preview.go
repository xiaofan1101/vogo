package cron

import (
	"context"

	"vogo/api/admin/monitor/cron/v1"
)

// Preview 预览 Cron 表达式接下来的触发时间
func (c *ControllerV1) Preview(ctx context.Context, req *v1.PreviewReq) (*v1.PreviewRes, error) {
	times, valid := c.cronSvc.Preview(req.Expression)
	return &v1.PreviewRes{Valid: valid, Times: times}, nil
}
