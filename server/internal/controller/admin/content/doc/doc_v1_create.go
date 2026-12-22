package doc

import (
	"context"

	"vogo/api/admin/content/doc/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	err := c.cmsSvc.DocumentCreate(ctx, &model.CmsArticleCreateInput{
		CategoryId: req.CategoryId, Title: req.Title, Slug: req.Slug, Summary: req.Summary,
		Content: req.Content, Status: req.Status, Sort: req.Sort, SeoTitle: req.SeoTitle,
		SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription,
	})
	return &v1.CreateRes{}, err
}
