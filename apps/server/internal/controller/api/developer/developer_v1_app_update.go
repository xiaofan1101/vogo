package developer

import (
	"context"

	"vogo/api/api/developer/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) AppUpdate(ctx context.Context, req *v1.AppUpdateReq) (*v1.AppUpdateRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.AppUpdateRes{}, c.openAPISvc.UpdateDeveloperApp(ctx, caller, model.OpenAPIDeveloperAppUpdateInput{Id: req.Id, Name: req.Name, Description: req.Description, IpAllowlist: req.IpAllowlist})
}
