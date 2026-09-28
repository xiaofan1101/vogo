package sms

import (
	"context"

	v1 "vogo/api/admin/sms"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	smsservice "vogo/internal/service/sms"
)

var SMS = cSMS{}

type cSMS struct{}

func (c *cSMS) TemplateList(ctx context.Context, req *v1.TemplateListReq) (*v1.TemplateListRes, error) {
	output, err := smsservice.SMS().TemplateList(ctx, &model.SmsTemplateListInput{Filters: req.Filters, Signature: req.Signature, ProviderTemplateId: req.ProviderTemplateId, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status})
	if err != nil {
		return nil, err
	}
	items := make([]v1.TemplateItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.TemplateItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Code: item.Code, Name: item.Name, Content: item.Content,
			ProviderTemplateId: item.ProviderTemplateId, Signature: item.Signature, Status: item.Status,
			Remark: item.Remark})
	}
	return &v1.TemplateListRes{Items: items, Total: output.Total}, nil
}

func (c *cSMS) TemplateSave(ctx context.Context, req *v1.TemplateSaveReq) (*v1.TemplateSaveRes, error) {
	id, err := smsservice.SMS().TemplateSave(ctx, &model.SmsTemplateSaveInput{Id: req.Id, Code: req.Code, Name: req.Name,
		Content: req.Content, ProviderTemplateId: req.ProviderTemplateId, Signature: req.Signature,
		Status: req.Status, Remark: req.Remark})
	return &v1.TemplateSaveRes{Id: id}, err
}

func (c *cSMS) TemplateDelete(ctx context.Context, req *v1.TemplateDeleteReq) (*v1.TemplateDeleteRes, error) {
	return &v1.TemplateDeleteRes{}, smsservice.SMS().TemplateDelete(ctx, req.Ids)
}

func (c *cSMS) TemplateStatus(ctx context.Context, req *v1.TemplateStatusReq) (*v1.TemplateStatusRes, error) {
	return &v1.TemplateStatusRes{}, smsservice.SMS().TemplateStatus(ctx, req.Ids, req.Status)
}

func (c *cSMS) VariableList(ctx context.Context, req *v1.VariableListReq) (*v1.VariableListRes, error) {
	output, err := smsservice.SMS().VariableList(ctx, &model.SmsVariableListInput{Filters: req.Filters, Example: req.Example, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status})
	if err != nil {
		return nil, err
	}
	items := make([]v1.VariableItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.VariableItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Code: item.Code, Name: item.Name, Example: item.Example,
			Status: item.Status, Remark: item.Remark})
	}
	return &v1.VariableListRes{Items: items, Total: output.Total}, nil
}

func (c *cSMS) VariableSave(ctx context.Context, req *v1.VariableSaveReq) (*v1.VariableSaveRes, error) {
	id, err := smsservice.SMS().VariableSave(ctx, &model.SmsVariableSaveInput{Id: req.Id, Code: req.Code, Name: req.Name,
		Example: req.Example, Status: req.Status, Remark: req.Remark})
	return &v1.VariableSaveRes{Id: id}, err
}

func (c *cSMS) VariableDelete(ctx context.Context, req *v1.VariableDeleteReq) (*v1.VariableDeleteRes, error) {
	return &v1.VariableDeleteRes{}, smsservice.SMS().VariableDelete(ctx, req.Ids)
}

func (c *cSMS) VariableStatus(ctx context.Context, req *v1.VariableStatusReq) (*v1.VariableStatusRes, error) {
	return &v1.VariableStatusRes{}, smsservice.SMS().VariableStatus(ctx, req.Ids, req.Status)
}

func (c *cSMS) Preview(ctx context.Context, req *v1.PreviewReq) (*v1.PreviewRes, error) {
	output, err := smsservice.SMS().Preview(ctx, &model.SmsPreviewInput{TemplateId: req.TemplateId, Variables: req.Variables})
	if err != nil {
		return nil, err
	}
	return &v1.PreviewRes{Content: output.Content, Variables: output.Variables}, nil
}

func (c *cSMS) Send(ctx context.Context, req *v1.SendReq) (*v1.SendRes, error) {
	output, err := smsservice.SMS().Send(ctx, &model.SmsSendInput{TemplateId: req.TemplateId, RequestId: req.RequestId,
		Phone: req.Phone, Variables: req.Variables})
	if output == nil {
		return nil, err
	}
	return &v1.SendRes{LogId: output.LogId, Status: output.Status}, err
}

func (c *cSMS) LogList(ctx context.Context, req *v1.LogListReq) (*v1.LogListRes, error) {
	output, err := smsservice.SMS().LogList(ctx, &model.SmsLogListInput{Filters: req.Filters, RequestId: req.RequestId, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize,
		TemplateCode: req.TemplateCode, Status: req.Status, Phone: req.Phone})
	if err != nil {
		return nil, err
	}
	items := make([]v1.LogItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.LogItem{Id: item.Id, RequestId: item.RequestId, TemplateId: item.TemplateId, TemplateCode: item.TemplateCode,
			PhoneMasked: item.PhoneMasked, TemplateSnapshot: item.TemplateSnapshot, Variables: item.Variables,
			Provider: item.Provider, ProviderMessageId: item.ProviderMessageId, Status: item.Status, Error: item.Error,
			SentAt: item.SentAt, CreatedAt: item.CreatedAt})
	}
	return &v1.LogListRes{Items: items, Total: output.Total}, nil
}
