package docs

import (
	"context"

	"vogo/api/api/docs/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
)

func (c *ControllerV1) Documents(ctx context.Context, req *v1.DocumentsReq) (*v1.DocumentsRes, error) {
	output, err := c.cmsSvc.PublicDocumentList(ctx, &model.CmsDocumentListInput{
		TenantId: req.TenantId, Host: bizctx.Host(ctx), CategoryId: req.CategoryId, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	return &v1.DocumentsRes{Items: mapDocumentSummaries(output.Items), Total: output.Total, TotalCapped: output.TotalCapped}, nil
}
