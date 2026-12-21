package apps

import (
	"context"

	"vogo/api/admin/system/apps/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	err := c.openAPIManagementSvc.UpdateApp(ctx, model.OpenAPIAppUpdateInput{
		Id: req.Id, Name: req.Name, Description: req.Description, ContactEmail: req.ContactEmail, Remark: req.Remark, OpenAPIAppGrant: mapGrant(req.GrantInput),
	})
	return &v1.UpdateRes{}, err
}
