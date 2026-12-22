package developer

import (
	"context"

	"vogo/api/api/developer/v1"
)

func (c *ControllerV1) Doc(ctx context.Context, req *v1.DocReq) (*v1.DocRes, error) {
	tenant, err := c.siteTenant(ctx, req.TenantId, req.Host)
	if err != nil {
		return nil, err
	}
	out, err := c.openAPISvc.DeveloperDoc(ctx, tenant, req.Code)
	if err != nil {
		return nil, err
	}
	return &v1.DocRes{DocItem: v1.DocItem{Code: out.Code, Name: out.Name, ServiceName: out.ServiceName, Method: out.Method, Path: out.Path}, Markdown: out.Markdown}, nil
}
