package content

import (
	"context"

	"vogo/api/api/content/v1"
)

func (c *ControllerV1) PortalArticleList(ctx context.Context, req *v1.PortalArticleListReq) (res *v1.PortalArticleListRes, err error) {
	output, err := c.cmsSvc.PortalArticleList(ctx, mapPortalArticleListInput(req))
	if err != nil {
		return nil, err
	}
	return mapPortalArticleListOutput(output), nil
}
