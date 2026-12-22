package openapi

import (
	"context"

	"vogo/api/admin/system/openapi/v1"
)

func (c *ControllerV1) Doc(ctx context.Context, req *v1.DocReq) (*v1.DocRes, error) {
	markdown, err := c.openAPIManagementSvc.APIDoc(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	return &v1.DocRes{Markdown: markdown}, nil
}
