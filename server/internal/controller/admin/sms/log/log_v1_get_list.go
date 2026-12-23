package log

import (
	"context"

	"vogo/api/admin/sms/log/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "smsLog", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	output, err := c.smsSvc.LogList(ctx, &model.SmsLogListInput{Filters: req.Filters, RequestId: req.RequestId, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize,
		TemplateCode: req.TemplateCode, Status: req.Status, Phone: req.Phone})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.Item{Id: item.Id, RequestId: item.RequestId, TemplateId: item.TemplateId, TemplateCode: item.TemplateCode,
			PhoneMasked: item.PhoneMasked, TemplateSnapshot: item.TemplateSnapshot, Variables: item.Variables,
			Provider: item.Provider, ProviderMessageId: item.ProviderMessageId, Status: item.Status, Error: item.Error,
			SentAt: item.SentAt, CreatedAt: item.CreatedAt})
	}
	return &v1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}
