package developer

import (
	"context"

	"vogo/api/api/developer/v1"
)

func (c *ControllerV1) Apps(ctx context.Context, req *v1.AppsReq) (*v1.AppsRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	out, err := c.openAPISvc.DeveloperApps(ctx, caller)
	if err != nil {
		return nil, err
	}
	items, err := listItems[v1.AppItem](out)
	if err != nil {
		return nil, err
	}
	return &v1.AppsRes{Items: items}, nil
}
