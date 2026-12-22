package template

import (
	"context"

	"vogo/api/admin/sms/template/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "smsTemplate", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.smsSvc.TemplateList(ctx, &model.SmsTemplateListInput{Filters: req.Filters, Signature: req.Signature, ProviderTemplateId: req.ProviderTemplateId, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Code: item.Code, Name: item.Name, Content: item.Content,
			ProviderTemplateId: item.ProviderTemplateId, Signature: item.Signature, Status: item.Status,
			Remark: item.Remark})
	}
	return &v1.GetListRes{Items: items, Total: output.Total}, nil
}
