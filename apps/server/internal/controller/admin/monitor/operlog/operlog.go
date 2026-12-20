package operlog

import (
	operlogv1 "vogo/api/admin/monitor/operlog/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapOperLogListInput(req *operlogv1.GetListReq) *model.OperLogListInput {
	return &model.OperLogListInput{Page: req.Page, PageSize: req.PageSize, Module: req.Module, Target: req.Target, Username: req.Username, Status: req.Status, BeginTime: req.BeginTime, EndTime: req.EndTime}
}

func mapOperLogListOutput(output *model.OperLogListOutput) *operlogv1.GetListRes {
	items := make([]operlogv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, operlogv1.Item{Id: item.Id, Title: item.Title, Method: item.Method, Url: item.Url, Ip: item.Ip, UserAgent: item.UserAgent, RequestBody: item.RequestBody, ResponseBody: item.ResponseBody, ChangeDetail: item.ChangeDetail, TargetType: item.TargetType, TargetIds: item.TargetIds, TraceId: item.TraceId, Status: item.Status, Duration: item.Duration, UserId: item.UserId, Username: item.Username, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &operlogv1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}
}
