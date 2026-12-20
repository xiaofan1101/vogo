package app

import (
	"context"

	"vogo/api/admin/configcenter/app/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.configCenterSvc.AppUpdate(ctx, model.ConfigCenterAppUpdateInput{Id: req.Id, ConfigCenterAppCreateInput: model.ConfigCenterAppCreateInput{AppId: req.AppId, Name: req.Name, Owner: req.Owner, Description: req.Description, Status: req.Status}})
	return &v1.UpdateRes{Id: id}, err
}
