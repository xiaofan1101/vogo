package smstemplates

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/smstemplates/v1"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	items, err := c.notificationCenterSvc.Templates(ctx, req.Keyword)
	if err != nil {
		return nil, err
	}
	res := &v1.GetListRes{}
	err = gconv.Scan(items, &res.Items)
	if res.Items == nil {
		res.Items = []v1.NotificationTemplateItem{}
	}
	return res, err
}
