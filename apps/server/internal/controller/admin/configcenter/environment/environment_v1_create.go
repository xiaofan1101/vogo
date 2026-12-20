package environment

import (
	"context"

	"vogo/api/admin/configcenter/environment/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.configCenterSvc.EnvironmentCreate(ctx, model.ConfigCenterEnvironmentCreateInput{
		AppId: req.AppId, Code: req.Code, Name: req.Name,
		RequireApproval: req.RequireApproval, Status: req.Status, Sort: req.Sort,
	})
	return &v1.CreateRes{Id: id}, err
}
