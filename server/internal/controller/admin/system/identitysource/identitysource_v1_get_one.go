package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
)

func (c *ControllerV1) GetOne(ctx context.Context, in *v1.GetOneReq) (*v1.GetOneRes, error) {
	item, err := c.identitySourceSvc.Detail(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	return identityDetailResponse(item)
}
