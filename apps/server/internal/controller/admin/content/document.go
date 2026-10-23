package content

import (
	"context"

	v1 "vogo/api/admin/content"
	"vogo/internal/model"
	contentservice "vogo/internal/service/content"
)

func (c *cCms) DocumentTree(ctx context.Context, req *v1.CmsDocumentTreeReq) (*v1.CmsDocumentTreeRes, error) {
	output, err := contentservice.Cms().DocumentTree(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.CmsDocumentTreeRes{Categories: mapCmsDocumentCategoryItems(output.Categories), Documents: mapCmsDocumentItems(output.Documents)}, nil
}

func (c *cCms) DocumentCategoryList(ctx context.Context, req *v1.CmsDocumentCategoryListReq) (*v1.CmsDocumentCategoryListRes, error) {
	output, err := contentservice.Cms().DocumentCategoryList(ctx, &model.CmsCategoryListInput{
		Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CmsDocumentCategoryListRes{Items: mapCmsDocumentCategoryItems(output.Items), Total: output.Total}, nil
}

func (c *cCms) DocumentCategorySave(ctx context.Context, req *v1.CmsDocumentCategorySaveReq) (*v1.CmsDocumentCategorySaveRes, error) {
	err := contentservice.Cms().DocumentCategorySave(ctx, &model.CmsCategoryEditInput{
		Id: req.Id, Pid: req.Pid, Name: req.Name, Slug: req.Slug, Status: req.Status, Sort: req.Sort, Remark: req.Remark,
	})
	return &v1.CmsDocumentCategorySaveRes{}, err
}

func (c *cCms) DocumentCategoryDelete(ctx context.Context, req *v1.CmsDocumentCategoryDeleteReq) (*v1.CmsDocumentCategoryDeleteRes, error) {
	err := contentservice.Cms().DocumentCategoryDelete(ctx, req.Ids)
	return &v1.CmsDocumentCategoryDeleteRes{}, err
}

func (c *cCms) DocumentCategoryStatus(ctx context.Context, req *v1.CmsDocumentCategoryStatusReq) (*v1.CmsDocumentCategoryStatusRes, error) {
	err := contentservice.Cms().DocumentCategoryStatus(ctx, req.Ids, req.Status)
	return &v1.CmsDocumentCategoryStatusRes{}, err
}

func (c *cCms) DocumentList(ctx context.Context, req *v1.CmsDocumentListReq) (*v1.CmsDocumentListRes, error) {
	output, err := contentservice.Cms().DocumentList(ctx, &model.CmsArticleListInput{
		Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, CategoryId: req.CategoryId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CmsDocumentListRes{Items: mapCmsDocumentItems(output.Items), Total: output.Total}, nil
}

func (c *cCms) DocumentSave(ctx context.Context, req *v1.CmsDocumentSaveReq) (*v1.CmsDocumentSaveRes, error) {
	err := contentservice.Cms().DocumentSave(ctx, &model.CmsArticleEditInput{
		Id: req.Id, CategoryId: req.CategoryId, Title: req.Title, Slug: req.Slug, Summary: req.Summary,
		Content: req.Content, Status: req.Status, Sort: req.Sort, SeoTitle: req.SeoTitle,
		SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription,
	})
	return &v1.CmsDocumentSaveRes{}, err
}

func (c *cCms) DocumentDelete(ctx context.Context, req *v1.CmsDocumentDeleteReq) (*v1.CmsDocumentDeleteRes, error) {
	err := contentservice.Cms().DocumentDelete(ctx, req.Ids)
	return &v1.CmsDocumentDeleteRes{}, err
}

func (c *cCms) DocumentStatus(ctx context.Context, req *v1.CmsDocumentStatusReq) (*v1.CmsDocumentStatusRes, error) {
	err := contentservice.Cms().DocumentStatus(ctx, req.Id, req.Status)
	return &v1.CmsDocumentStatusRes{}, err
}
