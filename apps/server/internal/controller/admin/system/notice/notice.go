package notice

import (
	noticev1 "vogo/api/admin/system/notice/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapNoticeListInput(req *noticev1.GetListReq) *model.NoticeListInput {
	return &model.NoticeListInput{Filters: req.Filters, TargetType: req.TargetType, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Title: req.Title, Type: req.Type, Status: req.Status}
}

func mapNoticeListOutput(output *model.NoticeListOutput) *noticev1.GetListRes {
	items := make([]noticev1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, noticev1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Title: item.Title, Content: item.Content, Type: item.Type, TargetType: item.TargetType, TargetIds: item.TargetIds, Status: item.Status, Remark: item.Remark, SourceKind: item.SourceKind, DeliverySettings: noticev1.DeliverySettings{Channels: item.DeliverySettings.Channels, SMSTemplateId: item.DeliverySettings.SMSTemplateId, SMSVariables: item.DeliverySettings.SMSVariables}})
	}
	return &noticev1.GetListRes{Items: items, Total: output.Total}
}

func mapNoticeCreateInput(req *noticev1.CreateReq) *model.NoticeCreateInput {
	var delivery *model.NoticeDeliverySettings
	if req.DeliverySettings != nil {
		delivery = &model.NoticeDeliverySettings{Channels: req.DeliverySettings.Channels, SMSTemplateId: req.DeliverySettings.SMSTemplateId, SMSVariables: req.DeliverySettings.SMSVariables}
	}
	return &model.NoticeCreateInput{DeliverySettings: delivery, Title: req.Title, Content: req.Content, Type: req.Type, TargetType: req.TargetType, TargetIds: req.TargetIds, Status: req.Status, Remark: req.Remark}
}

func mapNoticeUpdateInput(req *noticev1.UpdateReq) *model.NoticeUpdateInput {
	var delivery *model.NoticeDeliverySettings
	if req.DeliverySettings != nil {
		delivery = &model.NoticeDeliverySettings{Channels: req.DeliverySettings.Channels, SMSTemplateId: req.DeliverySettings.SMSTemplateId, SMSVariables: req.DeliverySettings.SMSVariables}
	}
	return &model.NoticeUpdateInput{Id: req.Id, NoticeCreateInput: model.NoticeCreateInput{DeliverySettings: delivery, Title: req.Title, Content: req.Content, Type: req.Type, TargetType: req.TargetType, TargetIds: req.TargetIds, Status: req.Status, Remark: req.Remark}}
}
