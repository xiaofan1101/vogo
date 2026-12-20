package channels

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/channels/v1"
)

func (c *ControllerV1) Options(ctx context.Context, req *v1.OptionsReq) (*v1.OptionsRes, error) {
	items, err := c.notificationCenterSvc.ChannelOptions(ctx)
	if err != nil {
		return nil, err
	}
	res := &v1.OptionsRes{Items: []v1.Option{}}
	err = gconv.Scan(items, &res.Items)
	return res, err
}
