package calllogs

import (
	"context"

	"vogo/api/admin/system/calllogs/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
)

func (c *ControllerV1) Usage(ctx context.Context, req *v1.UsageReq) (*v1.UsageRes, error) {
	out, err := c.openAPIManagementSvc.Usage(ctx, req.AppId, req.From, req.To)
	if err != nil {
		return nil, err
	}
	items, err := adminsystemctrl.OpenAPIListItems[v1.UsageItem](out)
	if err != nil {
		return nil, err
	}
	return &v1.UsageRes{Items: items}, nil
}
