package content

import (
	v1 "vogo/api/admin/content"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapCmsCategoryListInput(req *v1.CmsCategoryListReq) *model.CmsCategoryListInput {
	return &model.CmsCategoryListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Type: req.Type, Status: req.Status}
}

func mapCmsCategoryItems(items []model.CmsCategoryItem) []v1.CmsCategoryItem {
	result := make([]v1.CmsCategoryItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsCategoryItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Pid: item.Pid, Name: item.Name, Slug: item.Slug, Type: item.Type, Status: item.Status, Sort: item.Sort, Remark: item.Remark})
	}
	return result
}

func mapCmsCategoryListOutput(output *model.CmsCategoryListOutput) *v1.CmsCategoryListRes {
	return &v1.CmsCategoryListRes{Items: mapCmsCategoryItems(output.Items), Total: output.Total}
}

func mapCmsCategoryEditInput(req *v1.CmsCategoryEditReq) *model.CmsCategoryEditInput {
	return &model.CmsCategoryEditInput{Id: req.Id, Pid: req.Pid, Name: req.Name, Slug: req.Slug, Type: req.Type, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapCmsArticleListInput(req *v1.CmsArticleListReq) *model.CmsArticleListInput {
	return &model.CmsArticleListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, CategoryId: req.CategoryId, Type: req.Type, Status: req.Status}
}

func mapCmsArticleItems(items []model.CmsArticleItem) []v1.CmsArticleItem {
	result := make([]v1.CmsArticleItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsArticleItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, CategoryId: item.CategoryId, CategoryName: item.CategoryName,
			Title: item.Title, Slug: item.Slug, Summary: item.Summary, Content: item.Content,
			Cover: item.Cover, Type: item.Type, Status: item.Status, Sort: item.Sort,
			SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords, SeoDescription: item.SeoDescription,
			PublishedAt: item.PublishedAt,
		})
	}
	return result
}

func mapCmsArticleListOutput(output *model.CmsArticleListOutput) *v1.CmsArticleListRes {
	return &v1.CmsArticleListRes{Items: mapCmsArticleItems(output.Items), Total: output.Total}
}

func mapCmsArticleEditInput(req *v1.CmsArticleEditReq) *model.CmsArticleEditInput {
	return &model.CmsArticleEditInput{
		Id: req.Id, CategoryId: req.CategoryId, Title: req.Title, Slug: req.Slug,
		Summary: req.Summary, Content: req.Content, Cover: req.Cover, Type: req.Type,
		Status: req.Status, Sort: req.Sort, SeoTitle: req.SeoTitle,
		SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription,
	}
}
