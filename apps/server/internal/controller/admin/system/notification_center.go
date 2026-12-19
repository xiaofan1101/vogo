package system

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	api "vogo/api/admin/system"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	notificationservice "vogo/internal/service/notification"
	"vogo/utility/viewtime"
)

var NotificationCenter = cNotificationCenter{}

type cNotificationCenter struct{}

func (c *cNotificationCenter) Channels(ctx context.Context, req *api.NotificationChannelsReq) (*api.NotificationChannelsRes, error) {
	items, err := notificationservice.NotificationCenter().Channels(ctx)
	if err != nil {
		return nil, err
	}
	res := &api.NotificationChannelsRes{}
	err = gconv.Scan(items, &res.Items)
	return res, err
}
func (c *cNotificationCenter) SaveChannel(ctx context.Context, req *api.NotificationChannelSaveReq) (*api.NotificationChannelSaveRes, error) {
	var input model.NotificationChannelInput
	if err := gconv.Scan(req, &input); err != nil {
		return nil, err
	}
	return &api.NotificationChannelSaveRes{}, notificationservice.NotificationCenter().SaveChannel(ctx, input)
}
func (c *cNotificationCenter) Deliveries(ctx context.Context, req *api.NotificationDeliveriesReq) (*api.NotificationDeliveriesRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "delivery", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	var input model.NotificationDeliveryInput
	if err := gconv.Scan(req, &input); err != nil {
		return nil, err
	}
	items, total, totalCapped, err := notificationservice.NotificationCenter().Deliveries(ctx, input)
	if err != nil {
		return nil, err
	}
	return &api.NotificationDeliveriesRes{Items: mapNotificationDeliveries(items), Total: total, TotalCapped: totalCapped}, nil
}

// mapNotificationDeliveries 逐项转换投递记录；时间转成 UTC 的 RFC 3339（gconv 会转成不带时区的文字）。
func mapNotificationDeliveries(items []model.NotificationDeliveryItem) []api.NotificationDeliveryItem {
	result := make([]api.NotificationDeliveryItem, 0, len(items))
	for _, item := range items {
		result = append(result, api.NotificationDeliveryItem{
			Id: item.Id, NoticeId: item.NoticeId, Title: item.Title, UserName: item.UserName, ReceiverMasked: item.ReceiverMasked,
			Channel: item.Channel, Status: item.Status, Attempts: item.Attempts, Error: item.Error,
			CreatedAt: viewtime.Format(item.CreatedAt), SentAt: viewtime.Format(item.SentAt),
		})
	}
	return result
}
func (c *cNotificationCenter) Retry(ctx context.Context, req *api.NotificationRetryReq) (*api.NotificationRetryRes, error) {
	return &api.NotificationRetryRes{}, notificationservice.NotificationCenter().BatchRetry(ctx, req.Ids)
}
func (c *cNotificationCenter) Templates(ctx context.Context, req *api.NotificationTemplatesReq) (*api.NotificationTemplatesRes, error) {
	items, err := notificationservice.NotificationCenter().Templates(ctx, req.Keyword)
	if err != nil {
		return nil, err
	}
	res := &api.NotificationTemplatesRes{}
	err = gconv.Scan(items, &res.Items)
	if res.Items == nil {
		res.Items = []api.NotificationTemplateItem{}
	}
	return res, err
}

func (c *cNotificationCenter) MessageTemplates(ctx context.Context, req *api.NotificationMessageTemplatesReq) (*api.NotificationMessageTemplatesRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "templates", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	items, total, err := notificationservice.NotificationCenter().MessageTemplates(ctx, req.Keyword, req.Status, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	res := &api.NotificationMessageTemplatesRes{Items: []api.NotificationMessageTemplate{}, Total: total}
	err = gconv.Scan(items, &res.Items)
	return res, err
}
func (c *cNotificationCenter) SaveMessageTemplate(ctx context.Context, req *api.NotificationMessageTemplateSaveReq) (*api.NotificationMessageTemplateSaveRes, error) {
	var in model.NotificationMessageTemplate
	if err := gconv.Scan(req, &in); err != nil {
		return nil, err
	}
	return &api.NotificationMessageTemplateSaveRes{}, notificationservice.NotificationCenter().SaveMessageTemplate(ctx, in)
}
func (c *cNotificationCenter) PreviewTemplate(ctx context.Context, req *api.NotificationTemplatePreviewReq) (*api.NotificationTemplatePreviewRes, error) {
	title, content, err := notificationservice.NotificationCenter().PreviewTemplate(ctx, req.Title, req.Content, req.Variables)
	return &api.NotificationTemplatePreviewRes{Title: title, Content: content}, err
}
func (c *cNotificationCenter) Simulate(ctx context.Context, req *api.NotificationSimulateReq) (*api.NotificationSimulateRes, error) {
	status, request, err := notificationservice.NotificationCenter().Simulate(ctx, req.Channel, req.Title, req.Content, req.Outcome)
	return &api.NotificationSimulateRes{Mode: "simulation", Status: status, Request: request}, err
}

func (c *cNotificationCenter) ChannelOptions(ctx context.Context, req *api.NotificationChannelOptionsReq) (*api.NotificationChannelOptionsRes, error) {
	items, err := notificationservice.NotificationCenter().ChannelOptions(ctx)
	if err != nil {
		return nil, err
	}
	res := &api.NotificationChannelOptionsRes{Items: []api.NotificationChannelOption{}}
	err = gconv.Scan(items, &res.Items)
	return res, err
}

func (c *cNotificationCenter) TemplateStatus(ctx context.Context, req *api.NotificationTemplateStatusReq) (*api.NotificationTemplateStatusRes, error) {
	return &api.NotificationTemplateStatusRes{}, notificationservice.NotificationCenter().TemplateStatus(ctx, req.Ids, req.Status)
}
