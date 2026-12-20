package namespace

import (
	"context"

	"vogo/api/admin/configcenter/namespace/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.configCenterSvc.NamespaceUpdate(ctx, model.ConfigCenterNamespaceUpdateInput{Id: req.Id, ConfigCenterNamespaceCreateInput: model.ConfigCenterNamespaceCreateInput{ClusterId: req.ClusterId, Name: req.Name, Format: req.Format, IsPublic: req.IsPublic, Status: req.Status, Remark: req.Remark}})
	return &v1.UpdateRes{Id: id}, err
}
