package namespace

import (
	"context"

	"vogo/api/admin/configcenter/namespace/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.configCenterSvc.NamespaceCreate(ctx, model.ConfigCenterNamespaceCreateInput{
		ClusterId: req.ClusterId, Name: req.Name,
		Format: req.Format, IsPublic: req.IsPublic, Status: req.Status, Remark: req.Remark,
	})
	return &v1.CreateRes{Id: id}, err
}
