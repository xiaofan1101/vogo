package level

import (
	levelv1 "vogo/api/admin/member/level/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapMemberLevelListInput(req *levelv1.GetListReq) *model.MemberLevelListInput {
	return &model.MemberLevelListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status}
}

func mapMemberLevelListOutput(output *model.MemberLevelListOutput) *levelv1.GetListRes {
	items := make([]levelv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, levelv1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Code: item.Code, PointsMin: item.PointsMin, Discount: item.Discount, Status: item.Status, Remark: item.Remark})
	}
	return &levelv1.GetListRes{Items: items, Total: output.Total}
}

func mapMemberLevelCreateInput(req *levelv1.CreateReq) *model.MemberLevelCreateInput {
	return &model.MemberLevelCreateInput{Name: req.Name, Code: req.Code, PointsMin: req.PointsMin, Discount: req.Discount, Status: req.Status, Remark: req.Remark}
}

func mapMemberLevelUpdateInput(req *levelv1.UpdateReq) *model.MemberLevelUpdateInput {
	return &model.MemberLevelUpdateInput{Id: req.Id, MemberLevelCreateInput: model.MemberLevelCreateInput{Name: req.Name, Code: req.Code, PointsMin: req.PointsMin, Discount: req.Discount, Status: req.Status, Remark: req.Remark}}
}
