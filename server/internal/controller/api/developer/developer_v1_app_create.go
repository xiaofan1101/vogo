package developer

import (
	"context"

	"vogo/api/api/developer/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) AppCreate(ctx context.Context, req *v1.AppCreateReq) (*v1.AppCreateRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	id, err := c.openAPISvc.CreateDeveloperApp(ctx, caller, model.OpenAPIDeveloperAppInput{Name: req.Name, Description: req.Description, Reason: req.Reason, ApiCodes: req.ApiCodes})
	if err != nil {
		return nil, err
	}
	return &v1.AppCreateRes{Id: id}, nil
}
