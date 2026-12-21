package developer

import (
	"context"

	"vogo/api/api/developer/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) AppRequest(ctx context.Context, req *v1.AppRequestReq) (*v1.AppRequestRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.AppRequestRes{}, c.openAPISvc.RequestDeveloperAppAPIs(ctx, caller, model.OpenAPIDeveloperRequestInput{Id: req.Id, ApiCodes: req.ApiCodes, Reason: req.Reason})
}
