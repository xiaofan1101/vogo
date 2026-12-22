package config

import (
	"context"

	"vogo/api/admin/bot/config/v1"
	botcontroller "vogo/internal/controller/admin/bot"
)

func (c *ControllerV1) Groups(ctx context.Context, req *v1.GroupsReq) (*v1.GroupsRes, error) {
	groups, err := c.botSvc.Groups(ctx, toolInput(req.Target))
	if err != nil {
		return nil, err
	}
	return &v1.GroupsRes{Items: botcontroller.GroupItems(groups)}, nil
}
