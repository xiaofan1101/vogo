package docs

import (
	"context"

	"vogo/api/api/docs/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	contentservice "vogo/internal/service/content"
	"vogo/utility/viewtime"
)

var Docs = cDocs{}

type cDocs struct{}

func (c *cDocs) Tree(ctx context.Context, req *v1.TreeReq) (*v1.TreeRes, error) {
	output, err := contentservice.Cms().PublicDocumentTree(ctx, &model.CmsDocumentPublicInput{TenantId: req.TenantId, Host: bizctx.Host(ctx)})
	if err != nil {
		return nil, err
	}
	return &v1.TreeRes{Categories: mapCategories(output.Categories), Documents: mapDocuments(output.Documents)}, nil
}

func (c *cDocs) Search(ctx context.Context, req *v1.SearchReq) (*v1.SearchRes, error) {
	output, err := contentservice.Cms().PublicDocumentSearch(ctx, &model.CmsDocumentSearchInput{
		TenantId: req.TenantId, Host: bizctx.Host(ctx), Keyword: req.Keyword, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	return &v1.SearchRes{Items: mapDocuments(output.Items), Total: output.Total}, nil
}

func (c *cDocs) Detail(ctx context.Context, req *v1.DetailReq) (*v1.DetailRes, error) {
	output, err := contentservice.Cms().PublicDocumentDetail(ctx, &model.CmsDocumentDetailInput{
		TenantId: req.TenantId, Host: bizctx.Host(ctx), Slug: req.Slug,
	})
	if err != nil {
		return nil, err
	}
	return &v1.DetailRes{Item: mapDocuments([]model.CmsArticleItem{*output})[0]}, nil
}

func mapCategories(items []model.CmsCategoryItem) []v1.DocumentCategoryItem {
	result := make([]v1.DocumentCategoryItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.DocumentCategoryItem{Id: item.Id, Pid: item.Pid, Name: item.Name, Slug: item.Slug, Sort: item.Sort})
	}
	return result
}

func mapDocuments(items []model.CmsArticleItem) []v1.DocumentItem {
	result := make([]v1.DocumentItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.DocumentItem{
			Id: item.Id, CategoryId: item.CategoryId, CategoryName: item.CategoryName,
			Title: item.Title, Slug: item.Slug, Summary: item.Summary, Content: item.Content,
			Sort: item.Sort, SeoTitle: item.SeoTitle, SeoKeywords: item.SeoKeywords,
			SeoDescription: item.SeoDescription, PublishedAt: viewtime.Format(item.PublishedAt),
		})
	}
	return result
}
