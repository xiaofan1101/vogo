package pointslog

import (
	pointslogv1 "vogo/api/admin/member/pointslog/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapMemberPointsLogListInput(req *pointslogv1.GetListReq) *model.MemberPointsLogListInput {
	return &model.MemberPointsLogListInput{Filters: req.Filters, Username: req.Username, ChangeType: req.ChangeType, Reason: req.Reason, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, MemberId: req.MemberId}
}

func mapMemberPointsLogListOutput(output *model.MemberPointsLogListOutput) *pointslogv1.GetListRes {
	items := make([]pointslogv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, pointslogv1.Item{Id: item.Id, MemberId: item.MemberId, Username: item.Username, ChangeType: item.ChangeType, Points: item.Points, Balance: item.Balance, Reason: item.Reason, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &pointslogv1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}
}
