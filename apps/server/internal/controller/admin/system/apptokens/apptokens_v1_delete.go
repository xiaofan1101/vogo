package apptokens

import (
	"context"

	"vogo/api/admin/system/apptokens/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	return &v1.DeleteRes{}, c.openAPIManagementSvc.DeleteAppTokens(ctx, req.Ids)
}
