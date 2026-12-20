package templates

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/templates/v1"
	"vogo/internal/library/listfilter"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "templates", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	items, total, err := c.notificationCenterSvc.MessageTemplates(ctx, req.Keyword, req.Status, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	res := &v1.GetListRes{Items: []v1.NotificationMessageTemplate{}, Total: total}
	err = gconv.Scan(items, &res.Items)
	return res, err
}
