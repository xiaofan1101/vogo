package content

import (
	"context"

	"vogo/api/api/content/v1"
)

func (c *ControllerV1) PortalSiteConfig(ctx context.Context, req *v1.PortalSiteConfigReq) (res *v1.PortalSiteConfigRes, err error) {
	output, err := c.cmsSvc.PortalSiteConfig(ctx, mapTenantPublicConfigInput(req.TenantId, req.Host))
	if err != nil {
		return nil, err
	}
	return mapTenantPublicConfigOutput(output), nil
}
