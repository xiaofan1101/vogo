package content

import (
	v1 "vogo/api/admin/content"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapCmsArticleListInput(req *v1.CmsArticleListReq) *model.CmsArticleListInput {
	return &model.CmsArticleListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status}
}

func mapCmsArticleItems(items []model.CmsArticleItem) []v1.CmsArticleItem {
	result := make([]v1.CmsArticleItem, 0, len(items))
	for _, item := range items {
		result = append(result, mapCmsArticleItem(item))
	}
	return result
}

func mapCmsArticleItem(item model.CmsArticleItem) v1.CmsArticleItem {
	return v1.CmsArticleItem{
		AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
		Id:        item.Id, Title: item.Title, Slug: item.Slug, Summary: item.Summary, Content: item.Content,
		Cover: item.Cover, Type: item.Type, Status: item.Status, Sort: item.Sort,
		SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords, SeoDescription: item.SeoDescription,
		PublishedAt: viewtime.Format(item.PublishedAt),
	}
}

func mapCmsDocumentItems(items []model.CmsArticleItem) []v1.CmsDocumentItem {
	result := make([]v1.CmsDocumentItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsDocumentItem{
			CmsArticleItem: mapCmsArticleItem(item), CategoryId: item.CategoryId, CategoryName: item.CategoryName,
		})
	}
	return result
}

func mapCmsDocumentCategoryItems(items []model.CmsCategoryItem) []v1.CmsDocumentCategoryItem {
	result := make([]v1.CmsDocumentCategoryItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsDocumentCategoryItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Pid: item.Pid, Name: item.Name, Slug: item.Slug, Status: item.Status, Sort: item.Sort, Remark: item.Remark})
	}
	return result
}

func mapCmsArticleListOutput(output *model.CmsArticleListOutput) *v1.CmsArticleListRes {
	return &v1.CmsArticleListRes{Items: mapCmsArticleItems(output.Items), Total: output.Total, TotalCapped: output.TotalCapped}
}

func mapCmsArticleEditInput(req *v1.CmsArticleEditReq) *model.CmsArticleEditInput {
	return &model.CmsArticleEditInput{
		Id: req.Id, Title: req.Title, Slug: req.Slug,
		Summary: req.Summary, Content: req.Content, Cover: req.Cover,
		Status: req.Status, Sort: req.Sort, SeoTitle: req.SeoTitle,
		SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription,
	}
}
