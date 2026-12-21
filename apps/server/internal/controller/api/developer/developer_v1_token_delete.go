package developer

import (
	"context"

	"vogo/api/api/developer/v1"
)

func (c *ControllerV1) TokenDelete(ctx context.Context, req *v1.TokenDeleteReq) (*v1.TokenDeleteRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.TokenDeleteRes{}, c.openAPISvc.DeleteDeveloperToken(ctx, caller, req.Id)
}
