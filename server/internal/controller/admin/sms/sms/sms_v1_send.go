package sms

import (
	"context"

	"vogo/api/admin/sms/sms/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Send(ctx context.Context, req *v1.SendReq) (*v1.SendRes, error) {
	output, err := c.smsSvc.Send(ctx, &model.SmsSendInput{TemplateId: req.TemplateId, RequestId: req.RequestId,
		Phone: req.Phone, Variables: req.Variables})
	if output == nil {
		return nil, err
	}
	return &v1.SendRes{LogId: output.LogId, Status: output.Status}, err
}
