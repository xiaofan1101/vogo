package loginlog

import (
	loginlogv1 "vogo/api/admin/member/loginlog/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapMemberLoginLogListInput(req *loginlogv1.GetListReq) *model.MemberLoginLogListInput {
	return &model.MemberLoginLogListInput{Filters: req.Filters, Ip: req.Ip, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Success: req.Success}
}

func mapMemberLoginLogListOutput(output *model.MemberLoginLogListOutput) *loginlogv1.GetListRes {
	items := make([]loginlogv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, loginlogv1.Item{Id: item.Id, MemberId: item.MemberId, Username: item.Username, Ip: item.Ip, UserAgent: item.UserAgent, Success: item.Success, Message: item.Message, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &loginlogv1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}
}
