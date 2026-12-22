package logforward

import (
	"context"

	"vogo/api/admin/monitor/logforward/v1"
	"vogo/internal/model"
)

// Resend 从指定时间重新发送
func (c *ControllerV1) Resend(ctx context.Context, req *v1.ResendReq) (*v1.ResendRes, error) {
	return &v1.ResendRes{}, c.logForwardSvc.Resend(ctx, model.LogForwardResendInput{Id: req.Id, From: req.From, LogTypes: req.LogTypes})
}
