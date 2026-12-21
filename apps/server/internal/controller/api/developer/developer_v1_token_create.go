package developer

import (
	"context"

	"vogo/api/api/developer/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) TokenCreate(ctx context.Context, req *v1.TokenCreateReq) (*v1.TokenCreateRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	id, token, err := c.openAPISvc.CreateDeveloperToken(ctx, caller, model.OpenAPITokenCreateInput{AppId: req.AppId, Name: req.Name, ExpiresAt: req.ExpiresAt, Remark: req.Remark})
	if err != nil {
		return nil, err
	}
	return &v1.TokenCreateRes{Id: id, Token: token}, nil
}
