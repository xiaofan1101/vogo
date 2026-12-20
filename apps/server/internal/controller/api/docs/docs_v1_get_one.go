package docs

import (
	"context"

	"vogo/api/api/docs/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (*v1.GetOneRes, error) {
	output, err := c.cmsSvc.PublicDocumentDetail(ctx, &model.CmsDocumentDetailInput{
		TenantId: req.TenantId, Host: bizctx.Host(ctx), Slug: req.Slug,
	})
	if err != nil {
		return nil, err
	}
	return &v1.GetOneRes{Item: mapDocuments([]model.CmsArticleItem{output.Item})[0], CategoryPath: mapCategories(output.CategoryPath)}, nil
}
