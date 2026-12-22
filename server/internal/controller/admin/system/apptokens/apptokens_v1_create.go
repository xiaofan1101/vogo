package apptokens

import (
	"context"

	"vogo/api/admin/system/apptokens/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, token, err := c.openAPIManagementSvc.CreateAppToken(ctx, model.OpenAPITokenCreateInput{AppId: req.AppId, Name: req.Name, ExpiresAt: req.ExpiresAt, Remark: req.Remark})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: id, Token: token}, nil
}
