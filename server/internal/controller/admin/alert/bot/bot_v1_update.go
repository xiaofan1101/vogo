package bot

import (
	"context"

	"vogo/api/admin/alert/bot/v1"
	"vogo/internal/service/alertbot"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	return &v1.UpdateRes{}, alertbot.Update(ctx, inputFromFields(req.Id, req.Fields))
}
