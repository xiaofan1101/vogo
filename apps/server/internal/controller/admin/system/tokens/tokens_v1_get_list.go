package tokens

import (
	"context"

	"vogo/api/admin/system/tokens/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	items, total, err := c.openAPIManagementSvc.Tokens(ctx, req.Page, req.PageSize, req.Keyword)
	if err != nil {
		return nil, err
	}
	values, err := adminsystemctrl.OpenAPIListItems[v1.Item](items)
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: values, Total: total}, nil
}
