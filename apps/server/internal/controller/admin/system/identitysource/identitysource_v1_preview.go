package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
)

func (c *ControllerV1) Preview(ctx context.Context, in *v1.PreviewReq) (*v1.PreviewRes, error) {
	id, err := c.identitySourceSvc.Preview(ctx, in.Id)
	return &v1.PreviewRes{Id: id}, err
}
