package cronlog

import (
	cronlogv1 "vogo/api/admin/monitor/cronlog/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapCronLogListInput(req *cronlogv1.GetListReq) *model.CronLogListInput {
	return &model.CronLogListInput{TaskId: req.TaskId, Page: req.Page, PageSize: req.PageSize, Status: req.Status, TaskName: req.TaskName, InvokeTarget: req.InvokeTarget}
}

func mapCronLogItem(item model.CronLogItem) cronlogv1.Item {
	return cronlogv1.Item{TaskId: item.TaskId, TriggerKind: item.TriggerKind, CreatedAt: viewtime.Format(item.CreatedAt), Id: item.Id, TenantId: item.TenantId, TaskName: item.TaskName, InvokeTarget: item.InvokeTarget, Status: item.Status, Error: item.Error, Duration: item.Duration, StartedAt: viewtime.Format(item.StartedAt), FinishedAt: viewtime.Format(item.FinishedAt), RetryOf: item.RetryOf, ConfirmedBy: item.ConfirmedBy, ConfirmedAt: viewtime.Format(item.ConfirmedAt), ConfirmRemark: item.ConfirmRemark}
}

func mapCronLogListOutput(output *model.CronLogListOutput) *cronlogv1.GetListRes {
	items := make([]cronlogv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, mapCronLogItem(item))
	}
	return &cronlogv1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}
}
