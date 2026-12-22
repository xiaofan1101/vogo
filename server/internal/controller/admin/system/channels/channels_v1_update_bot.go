package channels

import (
	"context"

	"vogo/api/admin/system/channels/v1"
	botcontroller "vogo/internal/controller/admin/bot"
)

func (c *ControllerV1) UpdateBot(ctx context.Context, req *v1.UpdateBotReq) (*v1.UpdateBotRes, error) {
	return &v1.UpdateBotRes{}, c.notificationCenterSvc.UpdateBotChannel(ctx, req.Status, botcontroller.ConfigFromForm(req.Config))
}
