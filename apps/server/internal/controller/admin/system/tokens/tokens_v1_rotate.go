package tokens

import (
	"context"

	"vogo/api/admin/system/tokens/v1"
)

func (c *ControllerV1) Rotate(ctx context.Context, req *v1.RotateReq) (*v1.RotateRes, error) {
	token, err := c.openAPIManagementSvc.RotateToken(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.RotateRes{Token: token}, nil
}
