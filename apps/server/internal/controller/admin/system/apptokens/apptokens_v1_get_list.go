package apptokens

import (
	"context"

	"vogo/api/admin/system/apptokens/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	out, err := c.openAPIManagementSvc.AppTokens(ctx, req.AppId)
	if err != nil {
		return nil, err
	}
	items, err := adminsystemctrl.OpenAPIListItems[v1.Item](out)
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: items}, nil
}
