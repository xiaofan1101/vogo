package template

import (
	"context"

	"vogo/api/admin/sms/template/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.smsSvc.TemplateUpdate(ctx, &model.SmsTemplateUpdateInput{Id: req.Id, SmsTemplateCreateInput: model.SmsTemplateCreateInput{Code: req.Code, Name: req.Name, Content: req.Content, ProviderTemplateId: req.ProviderTemplateId, Signature: req.Signature, Status: req.Status, Remark: req.Remark}})
	return &v1.UpdateRes{Id: id}, err
}
