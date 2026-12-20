package docs

import (
	"context"

	"vogo/api/api/docs/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
)

func (c *ControllerV1) Search(ctx context.Context, req *v1.SearchReq) (*v1.SearchRes, error) {
	output, err := c.cmsSvc.PublicDocumentSearch(ctx, &model.CmsDocumentSearchInput{
		TenantId: req.TenantId, Host: bizctx.Host(ctx), Keyword: req.Keyword, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	return &v1.SearchRes{Items: mapDocuments(output.Items), Total: output.Total}, nil
}
