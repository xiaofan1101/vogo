package system

import (
	"context"
	"github.com/gogf/gf/v2/util/gconv"
	api "vogo/api/admin/system"
	"vogo/internal/model"
	"vogo/internal/service"
)

var NotificationCenter = cNotificationCenter{}

type cNotificationCenter struct{}

func (c *cNotificationCenter) Channels(ctx context.Context, req *api.NotificationChannelsReq) (*api.NotificationChannelsRes, error) {
	items, err := service.NotificationCenter().Channels(ctx)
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
	return &api.NotificationChannelSaveRes{}, service.NotificationCenter().SaveChannel(ctx, input)
}
func (c *cNotificationCenter) Deliveries(ctx context.Context, req *api.NotificationDeliveriesReq) (*api.NotificationDeliveriesRes, error) {
	var input model.NotificationDeliveryInput
	if err := gconv.Scan(req, &input); err != nil {
		return nil, err
	}
	items, total, err := service.NotificationCenter().Deliveries(ctx, input)
	if err != nil {
		return nil, err
	}
	res := &api.NotificationDeliveriesRes{Items: []api.NotificationDeliveryItem{}, Total: total}
	err = gconv.Scan(items, &res.Items)
	return res, err
}
func (c *cNotificationCenter) Retry(ctx context.Context, req *api.NotificationRetryReq) (*api.NotificationRetryRes, error) {
	return &api.NotificationRetryRes{}, service.NotificationCenter().Retry(ctx, req.Id)
}
func (c *cNotificationCenter) Templates(ctx context.Context, req *api.NotificationTemplatesReq) (*api.NotificationTemplatesRes, error) {
	items, err := service.NotificationCenter().Templates(ctx, req.Keyword)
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
	items, total, err := service.NotificationCenter().MessageTemplates(ctx, req.Keyword, req.Status, req.Page, req.PageSize)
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
	return &api.NotificationMessageTemplateSaveRes{}, service.NotificationCenter().SaveMessageTemplate(ctx, in)
}
func (c *cNotificationCenter) PreviewTemplate(ctx context.Context, req *api.NotificationTemplatePreviewReq) (*api.NotificationTemplatePreviewRes, error) {
	title, content, err := service.NotificationCenter().PreviewTemplate(ctx, req.Title, req.Content, req.Variables)
	return &api.NotificationTemplatePreviewRes{Title: title, Content: content}, err
}
func (c *cNotificationCenter) Simulate(ctx context.Context, req *api.NotificationSimulateReq) (*api.NotificationSimulateRes, error) {
	status, request, err := service.NotificationCenter().Simulate(ctx, req.Channel, req.Title, req.Content, req.Outcome)
	return &api.NotificationSimulateRes{Mode: "simulation", Status: status, Request: request}, err
}

func (c *cNotificationCenter) ChannelOptions(ctx context.Context, req *api.NotificationChannelOptionsReq) (*api.NotificationChannelOptionsRes, error) {
	items, err := service.NotificationCenter().ChannelOptions(ctx)
	if err != nil {
		return nil, err
	}
	res := &api.NotificationChannelOptionsRes{Items: []api.NotificationChannelOption{}}
	err = gconv.Scan(items, &res.Items)
	return res, err
}
