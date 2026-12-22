package developer

import (
	"context"

	"vogo/api/api/developer/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) TokenRotate(ctx context.Context, req *v1.TokenRotateReq) (*v1.TokenRotateRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	token, err := c.openAPISvc.RotateDeveloperToken(ctx, caller, model.OpenAPITokenRotateInput{Id: req.Id, Grace: req.Grace, ExpiresAt: req.ExpiresAt})
	if err != nil {
		return nil, err
	}
	return &v1.TokenRotateRes{Token: token}, nil
}
