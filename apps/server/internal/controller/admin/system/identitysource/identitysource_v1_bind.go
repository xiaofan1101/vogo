package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
)

func (c *ControllerV1) Bind(ctx context.Context, in *v1.BindReq) (*v1.BindRes, error) {
	return &v1.BindRes{}, c.identitySourceSvc.Bind(ctx, in.Id, in.UserId)
}
