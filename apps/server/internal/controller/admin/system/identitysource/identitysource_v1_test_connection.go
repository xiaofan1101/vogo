package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
)

func (c *ControllerV1) TestConnection(ctx context.Context, in *v1.TestConnectionReq) (*v1.TestConnectionRes, error) {
	msg, err := c.identitySourceSvc.Test(ctx, in.Id, in.Username, in.Password)
	return &v1.TestConnectionRes{Message: msg}, err
}
