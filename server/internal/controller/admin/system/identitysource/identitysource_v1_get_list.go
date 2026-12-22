package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
)

func (c *ControllerV1) GetList(ctx context.Context, in *v1.GetListReq) (*v1.GetListRes, error) {
	items, total, err := c.identitySourceSvc.List(ctx, identityQuery(in.Query))
	if err != nil {
		return nil, err
	}
	return identityListResponse(items, total)
}
