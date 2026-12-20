package environment

import (
	"context"

	"vogo/api/admin/agentmanager/environment/v1"
)

func (c *ControllerV1) Options(ctx context.Context, _ *v1.OptionsReq) (*v1.OptionsRes, error) {
	data, err := c.agentManagerSvc.RuntimeEnvironmentOptions(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Option, 0, len(data))
	for _, item := range data {
		items = append(items, v1.Option{
			Id: item.Id, Code: item.Code, Name: item.Name, IsDefault: item.IsDefault,
		})
	}
	return &v1.OptionsRes{Items: items}, nil
}
