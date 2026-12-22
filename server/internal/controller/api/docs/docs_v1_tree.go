package docs

import (
	"context"

	"vogo/api/api/docs/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
)

func (c *ControllerV1) Tree(ctx context.Context, req *v1.TreeReq) (*v1.TreeRes, error) {
	output, err := c.cmsSvc.PublicDocumentTree(ctx, &model.CmsDocumentTreeInput{
		TenantId: req.TenantId, Host: bizctx.Host(ctx), Pid: req.Pid, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	return &v1.TreeRes{Items: mapCategories(output.Items), Total: output.Total, TotalCapped: output.TotalCapped}, nil
}
