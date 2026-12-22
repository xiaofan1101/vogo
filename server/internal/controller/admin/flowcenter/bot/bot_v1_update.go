package bot

import (
	"context"

	"vogo/api/admin/flowcenter/bot/v1"
	botcontroller "vogo/internal/controller/admin/bot"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	return &v1.UpdateRes{}, c.flowCenterSvc.SaveBot(ctx, req.Status, botcontroller.ConfigFromForm(req.Config))
}
