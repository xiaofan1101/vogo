package bot

import (
	"context"

	"vogo/api/admin/alert/bot/v1"
	"vogo/internal/service/alertbot"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := alertbot.Create(ctx, inputFromFields(0, req.Fields))
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: id}, nil
}
