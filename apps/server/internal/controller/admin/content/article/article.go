package article

import (
	contentapi "vogo/api/admin/content"
	articlev1 "vogo/api/admin/content/article/v1"
	admincontentctrl "vogo/internal/controller/admin/content"
	"vogo/internal/model"
)

func mapCmsArticleListInput(req *articlev1.GetListReq) *model.CmsArticleListInput {
	return &model.CmsArticleListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status}
}

func mapCmsArticleItems(items []model.CmsArticleItem) []contentapi.CmsArticleItem {
	result := make([]contentapi.CmsArticleItem, 0, len(items))
	for _, item := range items {
		result = append(result, admincontentctrl.MapCmsArticleItem(item))
	}
	return result
}

func mapCmsArticleListOutput(output *model.CmsArticleListOutput) *articlev1.GetListRes {
	return &articlev1.GetListRes{Items: mapCmsArticleItems(output.Items), Total: output.Total, TotalCapped: output.TotalCapped}
}

func mapCmsArticleCreateInput(req *articlev1.CreateReq) *model.CmsArticleCreateInput {
	return &model.CmsArticleCreateInput{
		Title: req.Title, Slug: req.Slug,
		Summary: req.Summary, Content: req.Content, Cover: req.Cover,
		Status: req.Status, Sort: req.Sort, SeoTitle: req.SeoTitle,
		SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription,
	}
}

func mapCmsArticleUpdateInput(req *articlev1.UpdateReq) *model.CmsArticleUpdateInput {
	return &model.CmsArticleUpdateInput{Id: req.Id, CmsArticleCreateInput: model.CmsArticleCreateInput{Title: req.Title, Slug: req.Slug, Summary: req.Summary, Content: req.Content, Cover: req.Cover, Status: req.Status, Sort: req.Sort, SeoTitle: req.SeoTitle, SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription}}
}
