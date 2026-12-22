package channels

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/channels/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	var input model.NotificationChannelInput
	if err := gconv.Scan(req, &input); err != nil {
		return nil, err
	}
	return &v1.UpdateRes{}, c.notificationCenterSvc.UpdateChannel(ctx, input)
}
