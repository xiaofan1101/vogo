package bot

import (
	"context"

	"vogo/api/admin/flowcenter/bot/v1"
	botcontroller "vogo/internal/controller/admin/bot"
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (*v1.GetOneRes, error) {
	setting, err := c.flowCenterSvc.Bot(ctx)
	if err != nil {
		return nil, err
	}
	res := &v1.GetOneRes{Id: setting.ID, Status: setting.Status, AdminOrigin: setting.AdminOrigin}
	if setting.Config != nil {
		view := botcontroller.ViewFromConfig(*setting.Config)
		res.Config = &view
	}
	return res, nil
}
