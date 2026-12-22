package loginlog

import (
	loginlogv1 "vogo/api/admin/monitor/loginlog/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapLoginLogListInput(req *loginlogv1.GetListReq) *model.LoginLogListInput {
	return &model.LoginLogListInput{AlertReason: req.AlertReason, Page: req.Page, PageSize: req.PageSize, Username: req.Username, Ip: req.Ip, Status: req.Status, BeginTime: req.BeginTime, EndTime: req.EndTime}
}

func mapLoginLogListOutput(output *model.LoginLogListOutput) *loginlogv1.GetListRes {
	items := make([]loginlogv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, loginlogv1.Item{AlertReason: item.AlertReason, Id: item.Id, Username: item.Username, Ip: item.Ip, Location: item.Location, Browser: item.Browser, Os: item.Os, Status: item.Status, Msg: item.Msg, LoginTime: viewtime.Format(item.LoginTime)})
	}
	return &loginlogv1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}
}
