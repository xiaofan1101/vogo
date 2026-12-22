package apptokens

import (
	"context"

	"vogo/api/admin/system/apptokens/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Rotate(ctx context.Context, req *v1.RotateReq) (*v1.RotateRes, error) {
	token, err := c.openAPIManagementSvc.RotateAppToken(ctx, model.OpenAPITokenRotateInput{Id: req.Id, Grace: req.Grace, ExpiresAt: req.ExpiresAt})
	if err != nil {
		return nil, err
	}
	return &v1.RotateRes{Token: token}, nil
}
