package developer

import (
	"context"

	"vogo/api/api/developer/v1"
)

func (c *ControllerV1) Docs(ctx context.Context, req *v1.DocsReq) (*v1.DocsRes, error) {
	tenant, err := c.siteTenant(ctx, req.TenantId, req.Host)
	if err != nil {
		return nil, err
	}
	out, err := c.openAPISvc.DeveloperDocs(ctx, tenant)
	if err != nil {
		return nil, err
	}
	items, err := listItems[v1.DocItem](out)
	if err != nil {
		return nil, err
	}
	return &v1.DocsRes{Items: items}, nil
}
