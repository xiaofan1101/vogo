package platformtenant

import (
	"context"

	"vogo/api/admin/agentmanager/platformtenant/v1"
)

func (c *ControllerV1) Options(ctx context.Context, req *v1.OptionsReq) (*v1.OptionsRes, error) {
	_ = req
	data, err := c.agentManagerSvc.PlatformTenantOptions(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Option, 0, len(data))
	for _, item := range data {
		items = append(items, v1.Option{Id: item.Id, Name: item.Name, Status: item.Status})
	}
	return &v1.OptionsRes{Items: items}, nil
}
