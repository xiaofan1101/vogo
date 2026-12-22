package apps

import (
	"context"

	"vogo/api/admin/system/apps/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	out, err := c.openAPIManagementSvc.Apps(ctx, model.OpenAPIAppListInput{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status, OwnerType: req.OwnerType})
	if err != nil {
		return nil, err
	}
	items, err := adminsystemctrl.OpenAPIListItems[v1.Item](out.Items)
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: items, Total: out.Total, PendingCount: out.PendingCount}, nil
}
