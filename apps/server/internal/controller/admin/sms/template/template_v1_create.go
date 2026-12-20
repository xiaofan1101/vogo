package template

import (
	"context"

	"vogo/api/admin/sms/template/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.smsSvc.TemplateCreate(ctx, &model.SmsTemplateCreateInput{Code: req.Code, Name: req.Name,
		Content: req.Content, ProviderTemplateId: req.ProviderTemplateId, Signature: req.Signature,
		Status: req.Status, Remark: req.Remark})
	return &v1.CreateRes{Id: id}, err
}
