package openapi

import (
	"context"

	"vogo/api/admin/system/openapi/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	items, err := c.openAPIManagementSvc.APIs(ctx)
	if err != nil {
		return nil, err
	}
	values, err := adminsystemctrl.OpenAPIListItems[v1.RegistrationItem](items)
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: values}, nil
}
