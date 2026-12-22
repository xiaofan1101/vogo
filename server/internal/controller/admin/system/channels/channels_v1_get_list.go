package channels

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/channels/v1"
	botcontroller "vogo/internal/controller/admin/bot"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	channels, err := c.notificationCenterSvc.Channels(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(channels))
	for _, channel := range channels {
		config := channel.Bot
		channel.Bot = nil
		var item v1.Item
		if err = gconv.Scan(channel, &item); err != nil {
			return nil, err
		}
		if config != nil {
			view := botcontroller.ViewFromConfig(*config)
			item.Bot = &view
		}
		items = append(items, item)
	}
	return &v1.GetListRes{Items: items}, nil
}
