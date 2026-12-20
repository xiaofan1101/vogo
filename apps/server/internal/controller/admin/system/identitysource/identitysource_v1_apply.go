package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
)

func (c *ControllerV1) Apply(ctx context.Context, in *v1.ApplyReq) (*v1.ApplyRes, error) {
	return &v1.ApplyRes{}, c.identitySourceSvc.Apply(ctx, in.Id)
}
