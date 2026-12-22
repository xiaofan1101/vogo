package notice

import (
	noticev1 "vogo/api/admin/system/notice/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility/batchids"
	"vogo/utility/viewtime"
)

func mapNoticeListInput(req *noticev1.GetListReq) *model.NoticeListInput {
	return &model.NoticeListInput{Filters: req.Filters, TargetType: req.TargetType, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Title: req.Title, Type: req.Type, Status: req.Status}
}

func mapNoticeListOutput(output *model.NoticeListOutput) *noticev1.GetListRes {
	items := make([]noticev1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, noticev1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Title: item.Title, Content: item.Content, Type: item.Type, TargetType: item.TargetType, TargetIds: batchids.Strings(item.TargetIds), Status: item.Status, Remark: item.Remark, SourceKind: item.SourceKind, DeliverySettings: noticev1.DeliverySettings{Channels: item.DeliverySettings.Channels, SMSTemplateId: item.DeliverySettings.SMSTemplateId, SMSVariables: item.DeliverySettings.SMSVariables},
			PublishedAt: viewtime.Format(item.PublishedAt), RecipientCount: item.RecipientCount, ReadCount: item.ReadCount, DeliveryCounts: item.DeliveryCounts})
	}
	return &noticev1.GetListRes{Items: items, Total: output.Total}
}

func mapNoticeCreateInput(req *noticev1.CreateReq) *model.NoticeCreateInput {
	return &model.NoticeCreateInput{DeliverySettings: mapNoticeDeliverySettings(req.DeliverySettings), Title: req.Title, Content: req.Content, Type: req.Type, TargetType: req.TargetType, TargetIds: req.TargetIds, Status: req.Status, Remark: req.Remark}
}

func mapNoticeUpdateInput(req *noticev1.UpdateReq) *model.NoticeUpdateInput {
	return &model.NoticeUpdateInput{Id: req.Id, NoticeCreateInput: model.NoticeCreateInput{DeliverySettings: mapNoticeDeliverySettings(req.DeliverySettings), Title: req.Title, Content: req.Content, Type: req.Type, TargetType: req.TargetType, TargetIds: req.TargetIds, Status: req.Status, Remark: req.Remark}}
}

func mapNoticeDeliverySettings(input *noticev1.DeliverySettingsInput) *model.NoticeDeliverySettings {
	if input == nil {
		return nil
	}
	return &model.NoticeDeliverySettings{Channels: input.Channels, SMSTemplateId: input.SMSTemplateId, SMSVariables: input.SMSVariables}
}

func mapNoticePublishPreviewInput(req *noticev1.PublishPreviewReq) *model.NoticePublishPreviewInput {
	return &model.NoticePublishPreviewInput{Id: req.Id, TargetType: req.TargetType, TargetIds: req.TargetIds, DeliverySettings: mapNoticeDeliverySettings(req.DeliverySettings)}
}

func mapNoticeSendPreview(preview *model.NoticeSendPreview) noticev1.SendPreview {
	channels := make([]noticev1.ChannelSendPreview, 0, len(preview.Channels))
	for _, item := range preview.Channels {
		channels = append(channels, noticev1.ChannelSendPreview(item))
	}
	return noticev1.SendPreview{RecipientCount: preview.RecipientCount, Channels: channels}
}
