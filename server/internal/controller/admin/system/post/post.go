package post

import (
	postv1 "vogo/api/admin/system/post/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapPostListInput(req *postv1.GetListReq) *model.PostListInput {
	return &model.PostListInput{Filters: req.Filters, Code: req.Code, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Name: req.Name, Status: req.Status}
}

func mapPostListOutput(output *model.PostListOutput) *postv1.GetListRes {
	items := make([]postv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, postv1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Code: item.Code, Status: item.Status, Sort: item.Sort, Remark: item.Remark})
	}
	return &postv1.GetListRes{Items: items, Total: output.Total}
}

func mapPostCreateInput(req *postv1.CreateReq) *model.PostCreateInput {
	return &model.PostCreateInput{Name: req.Name, Code: req.Code, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapPostUpdateInput(req *postv1.UpdateReq) *model.PostUpdateInput {
	return &model.PostUpdateInput{Id: req.Id, PostCreateInput: model.PostCreateInput{Name: req.Name, Code: req.Code, Status: req.Status, Sort: req.Sort, Remark: req.Remark}}
}
