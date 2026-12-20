package channels

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/channels/v1"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	items, err := c.notificationCenterSvc.Channels(ctx)
	if err != nil {
		return nil, err
	}
	res := &v1.GetListRes{}
	err = gconv.Scan(items, &res.Items)
	return res, err
}
