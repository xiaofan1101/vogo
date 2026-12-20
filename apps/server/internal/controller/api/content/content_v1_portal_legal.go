package content

import (
	"context"

	"vogo/api/api/content/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) PortalLegal(ctx context.Context, req *v1.PortalLegalReq) (res *v1.PortalLegalRes, err error) {
	output, err := c.cmsSvc.PortalLegal(ctx, &model.PortalLegalInput{TenantId: req.TenantId, Host: req.Host, Kind: req.Kind})
	if err != nil {
		return nil, err
	}
	return mapPortalLegalOutput(output), nil
}
