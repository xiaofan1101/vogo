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

func mapCmsPageListInput(req *v1.CmsPageListReq) *model.CmsPageListInput {
	return &model.CmsPageListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status}
}

func mapCmsPageItems(items []model.CmsPageItem) []v1.CmsPageItem {
	result := make([]v1.CmsPageItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsPageItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, Title: item.Title, Slug: item.Slug, Status: item.Status, Sort: item.Sort,
			SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords, SeoDescription: item.SeoDescription,
			Remark: item.Remark,
		})
	}
	return result
}

func mapCmsPageListOutput(output *model.CmsPageListOutput) *v1.CmsPageListRes {
	return &v1.CmsPageListRes{Items: mapCmsPageItems(output.Items), Total: output.Total}
}

func mapCmsPageEditInput(req *v1.CmsPageEditReq) *model.CmsPageEditInput {
	return &model.CmsPageEditInput{
		Id: req.Id, Title: req.Title, Slug: req.Slug, Status: req.Status, Sort: req.Sort,
		SeoTitle: req.SeoTitle, SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription,
		Remark: req.Remark,
	}
}

func mapCmsBlockListInput(req *v1.CmsBlockListReq) *model.CmsBlockListInput {
	return &model.CmsBlockListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, PageSlug: req.PageSlug, Keyword: req.Keyword, Status: req.Status}
}

func mapCmsBlockItems(items []model.CmsBlockItem) []v1.CmsBlockItem {
	result := make([]v1.CmsBlockItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.CmsBlockItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, PageSlug: item.PageSlug, Code: item.Code, Title: item.Title,
			Subtitle: item.Subtitle, Content: item.Content, Image: item.Image, LinkUrl: item.LinkUrl,
			Extra: item.Extra, Status: item.Status, Sort: item.Sort,
		})
	}
	return result
}

func mapCmsBlockListOutput(output *model.CmsBlockListOutput) *v1.CmsBlockListRes {
	return &v1.CmsBlockListRes{Items: mapCmsBlockItems(output.Items), Total: output.Total}
}

func mapCmsBlockEditInput(req *v1.CmsBlockEditReq) *model.CmsBlockEditInput {
	return &model.CmsBlockEditInput{
		Id: req.Id, PageSlug: req.PageSlug, Code: req.Code, Title: req.Title,
		Subtitle: req.Subtitle, Content: req.Content, Image: req.Image, LinkUrl: req.LinkUrl,
		Extra: req.Extra, Status: req.Status, Sort: req.Sort,
	}
}
