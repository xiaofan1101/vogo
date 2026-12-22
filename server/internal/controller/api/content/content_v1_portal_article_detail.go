package content

import (
	"context"

	"vogo/api/api/content/v1"
)

func (c *ControllerV1) PortalArticleDetail(ctx context.Context, req *v1.PortalArticleDetailReq) (res *v1.PortalArticleDetailRes, err error) {
	output, err := c.cmsSvc.PortalArticleDetail(ctx, mapPortalArticleDetailInput(req))
	if err != nil {
		return nil, err
	}
	return mapPortalArticleDetailOutput(output), nil
}
