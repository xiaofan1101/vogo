package app

import (
	"context"

	"vogo/api/admin/configcenter/app/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.configCenterSvc.AppCreate(ctx, model.ConfigCenterAppCreateInput{
		AppId: req.AppId, Name: req.Name, Owner: req.Owner,
		Description: req.Description, Status: req.Status,
	})
	return &v1.CreateRes{Id: id}, err
}
