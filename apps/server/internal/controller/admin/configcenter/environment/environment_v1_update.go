package environment

import (
	"context"

	"vogo/api/admin/configcenter/environment/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.configCenterSvc.EnvironmentUpdate(ctx, model.ConfigCenterEnvironmentUpdateInput{Id: req.Id, ConfigCenterEnvironmentCreateInput: model.ConfigCenterEnvironmentCreateInput{AppId: req.AppId, Code: req.Code, Name: req.Name, RequireApproval: req.RequireApproval, Status: req.Status, Sort: req.Sort}})
	return &v1.UpdateRes{Id: id}, err
}
