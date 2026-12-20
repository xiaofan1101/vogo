package tokens

import (
	"context"

	"vogo/api/admin/system/tokens/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	if err := c.openAPIManagementSvc.DeleteToken(ctx, req.Ids); err != nil {
		return nil, err
	}
	return &v1.DeleteRes{}, nil
}
