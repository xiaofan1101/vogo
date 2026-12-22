package bot

import (
	"context"

	"vogo/api/admin/alert/bot/v1"
	"vogo/internal/service/alertbot"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	return &v1.DeleteRes{}, alertbot.Delete(ctx, req.Ids)
}
