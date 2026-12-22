package config

import (
	"context"

	api "vogo/api/admin/bot"
	"vogo/api/admin/bot/config/v1"
	"vogo/internal/library/i18n"
)

func (c *ControllerV1) BindStatus(ctx context.Context, req *v1.BindStatusReq) (*v1.BindStatusRes, error) {
	state, err := c.botSvc.Bind(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return &v1.BindStatusRes{Status: state.Status, Group: api.Group{ID: state.GroupID, Name: state.GroupName}, Sender: state.Sender,
		Reason: i18n.T(ctx, state.Reason.Key, state.Reason.Params)}, nil
}
