package developer

import (
	"context"

	"vogo/api/api/developer/v1"
)

func (c *ControllerV1) App(ctx context.Context, req *v1.AppReq) (*v1.AppRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	out, err := c.openAPISvc.DeveloperApp(ctx, caller, req.Id)
	if err != nil {
		return nil, err
	}
	items, err := listItems[v1.AppItem]([]any{out})
	if err != nil {
		return nil, err
	}
	return &v1.AppRes{AppItem: items[0]}, nil
}
