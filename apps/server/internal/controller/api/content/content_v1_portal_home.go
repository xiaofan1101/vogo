package content

import (
	"context"

	"vogo/api/api/content/v1"
)

func (c *ControllerV1) PortalHome(ctx context.Context, req *v1.PortalHomeReq) (res *v1.PortalHomeRes, err error) {
	output, err := c.cmsSvc.PortalHome(ctx, mapPortalHomeInput(req))
	if err != nil {
		return nil, err
	}
	return mapPortalHomeOutput(output), nil
}
