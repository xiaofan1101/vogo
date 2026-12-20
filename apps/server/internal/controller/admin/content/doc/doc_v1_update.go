package doc

import (
	"context"

	"vogo/api/admin/content/doc/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	err := c.cmsSvc.DocumentUpdate(ctx, &model.CmsArticleUpdateInput{Id: req.Id, CmsArticleCreateInput: model.CmsArticleCreateInput{CategoryId: req.CategoryId, Title: req.Title, Slug: req.Slug, Summary: req.Summary, Content: req.Content, Status: req.Status, Sort: req.Sort, SeoTitle: req.SeoTitle, SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription}})
	return &v1.UpdateRes{}, err
}
