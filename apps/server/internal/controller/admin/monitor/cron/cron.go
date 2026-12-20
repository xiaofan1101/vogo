package cron

import (
	cronv1 "vogo/api/admin/monitor/cron/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapCronListInput(req *cronv1.GetListReq) *model.CronListInput {
	return &model.CronListInput{Filters: req.Filters, InvokeTarget: req.InvokeTarget, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Name: req.Name, GroupName: req.GroupName, Status: req.Status}
}

func mapCronListOutput(output *model.CronListOutput) *cronv1.GetListRes {
	items := make([]cronv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, cronv1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, GroupName: item.GroupName, InvokeTarget: item.InvokeTarget, CronExpression: item.CronExpression, MisfirePolicy: item.MisfirePolicy, Concurrent: item.Concurrent, Status: item.Status, Remark: item.Remark, NextTriggerAt: viewtime.Format(item.NextTriggerAt),
			LastRunStatus: item.LastRunStatus, LastRunAt: viewtime.Format(item.LastRunAt), LastRunError: item.LastRunError})
	}
	return &cronv1.GetListRes{Items: items, Total: output.Total}
}

func mapCronCreateInput(req *cronv1.CreateReq) *model.CronCreateInput {
	return &model.CronCreateInput{Name: req.Name, GroupName: req.GroupName, InvokeTarget: req.InvokeTarget, CronExpression: req.CronExpression, MisfirePolicy: req.MisfirePolicy, Concurrent: req.Concurrent, Status: req.Status, Remark: req.Remark}
}

func mapCronUpdateInput(req *cronv1.UpdateReq) *model.CronUpdateInput {
	return &model.CronUpdateInput{Id: req.Id, CronCreateInput: model.CronCreateInput{Name: req.Name, GroupName: req.GroupName, InvokeTarget: req.InvokeTarget, CronExpression: req.CronExpression, MisfirePolicy: req.MisfirePolicy, Concurrent: req.Concurrent, Status: req.Status, Remark: req.Remark}}
}
