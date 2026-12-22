package sms

import (
	"context"

	"vogo/api/admin/sms/sms/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Preview(ctx context.Context, req *v1.PreviewReq) (*v1.PreviewRes, error) {
	output, err := c.smsSvc.Preview(ctx, &model.SmsPreviewInput{TemplateId: req.TemplateId, Variables: req.Variables})
	if err != nil {
		return nil, err
	}
	return &v1.PreviewRes{Content: output.Content, Variables: output.Variables}, nil
}
