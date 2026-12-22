package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, in *v1.DeleteReq) (*v1.DeleteRes, error) {
	return &v1.DeleteRes{}, c.identitySourceSvc.Delete(ctx, in.Id)
}
