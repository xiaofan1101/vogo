package apps

import (
	"context"

	"vogo/api/admin/system/apps/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.openAPIManagementSvc.CreateApp(ctx, model.OpenAPIAppCreateInput{
		Name: req.Name, Description: req.Description, ContactEmail: req.ContactEmail, Remark: req.Remark, Status: req.Status, OpenAPIAppGrant: mapGrant(req.GrantInput),
	})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: id}, nil
}
