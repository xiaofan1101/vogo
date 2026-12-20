package openapi

import (
	"context"

	"vogo/api/admin/system/openapi/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
)

func (c *ControllerV1) Options(ctx context.Context, req *v1.OptionsReq) (*v1.OptionsRes, error) {
	items, err := c.openAPIManagementSvc.Options(ctx, req.Kind, req.Keyword, req.ParentId)
	if err != nil {
		return nil, err
	}
	values, err := adminsystemctrl.OpenAPIListItems[v1.Option](items)
	if err != nil {
		return nil, err
	}
	return &v1.OptionsRes{Items: values}, nil
}
