package site

import (
	"context"

	"vogo/api/admin/content/site/v1"
)

func (c *ControllerV1) Get(ctx context.Context, req *v1.GetReq) (res *v1.GetRes, err error) {
	output, err := c.cmsSvc.SiteGet(ctx)
	if err != nil {
		return nil, err
	}
	return mapCmsSiteOutput(output), nil
}
