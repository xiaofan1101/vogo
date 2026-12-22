package bot

import (
	"context"

	"vogo/api/admin/alert/bot/v1"
	"vogo/internal/service/alertbot"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	return &v1.StatusRes{}, alertbot.SetStatus(ctx, req.Ids, req.Status)
}
