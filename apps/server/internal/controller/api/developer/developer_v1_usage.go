package developer

import (
	"context"

	"vogo/api/api/developer/v1"
)

func (c *ControllerV1) Usage(ctx context.Context, req *v1.UsageReq) (*v1.UsageRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	out, err := c.openAPISvc.DeveloperUsage(ctx, caller, req.AppId, req.From, req.To)
	if err != nil {
		return nil, err
	}
	items, err := listItems[v1.UsageItem](out)
	if err != nil {
		return nil, err
	}
	return &v1.UsageRes{Items: items}, nil
}
