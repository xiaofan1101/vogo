package config

import (
	"context"

	api "vogo/api/admin/bot"
	"vogo/api/admin/bot/config/v1"
)

func (c *ControllerV1) CreateGroup(ctx context.Context, req *v1.CreateGroupReq) (*v1.CreateGroupRes, error) {
	group, skipped, err := c.botSvc.CreateGroup(ctx, toolInput(req.Target), req.Name, req.UserIDs)
	if err != nil {
		return nil, err
	}
	return &v1.CreateGroupRes{Group: api.Group(group), Skipped: skipped}, nil
}
