package developer

import (
	"context"

	"vogo/api/api/developer/v1"
)

func (c *ControllerV1) AppDelete(ctx context.Context, req *v1.AppDeleteReq) (*v1.AppDeleteRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.AppDeleteRes{}, c.openAPISvc.DeleteDeveloperApp(ctx, caller, req.Id)
}
